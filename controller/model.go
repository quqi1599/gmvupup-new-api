package controller

import (
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/ai360"
	"github.com/QuantumNous/new-api/relay/channel/lingyiwanwu"
	"github.com/QuantumNous/new-api/relay/channel/minimax"
	"github.com/QuantumNous/new-api/relay/channel/moonshot"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

// https://platform.openai.com/docs/api-reference/models/list

var openAIModels []dto.OpenAIModels
var openAIModelsMap map[string]dto.OpenAIModels
var channelId2Models map[int][]string

func init() {
	// https://platform.openai.com/docs/models/model-endpoint-compatibility
	for i := 0; i < constant.APITypeDummy; i++ {
		if i == constant.APITypeAIProxyLibrary {
			continue
		}
		adaptor := relay.GetAdaptor(i)
		channelName := adaptor.GetChannelName()
		modelNames := adaptor.GetModelList()
		for _, modelName := range modelNames {
			openAIModels = append(openAIModels, dto.OpenAIModels{
				Id:      modelName,
				Object:  "model",
				Created: 1626777600,
				OwnedBy: channelName,
			})
		}
	}
	for _, modelName := range ai360.ModelList {
		openAIModels = append(openAIModels, dto.OpenAIModels{
			Id:      modelName,
			Object:  "model",
			Created: 1626777600,
			OwnedBy: ai360.ChannelName,
		})
	}
	for _, modelName := range moonshot.ModelList {
		openAIModels = append(openAIModels, dto.OpenAIModels{
			Id:      modelName,
			Object:  "model",
			Created: 1626777600,
			OwnedBy: moonshot.ChannelName,
		})
	}
	for _, modelName := range lingyiwanwu.ModelList {
		openAIModels = append(openAIModels, dto.OpenAIModels{
			Id:      modelName,
			Object:  "model",
			Created: 1626777600,
			OwnedBy: lingyiwanwu.ChannelName,
		})
	}
	for _, modelName := range minimax.ModelList {
		openAIModels = append(openAIModels, dto.OpenAIModels{
			Id:      modelName,
			Object:  "model",
			Created: 1626777600,
			OwnedBy: minimax.ChannelName,
		})
	}
	for modelName, _ := range constant.MidjourneyModel2Action {
		openAIModels = append(openAIModels, dto.OpenAIModels{
			Id:      modelName,
			Object:  "model",
			Created: 1626777600,
			OwnedBy: "midjourney",
		})
	}
	openAIModelsMap = make(map[string]dto.OpenAIModels)
	for _, aiModel := range openAIModels {
		openAIModelsMap[aiModel.Id] = aiModel
	}
	channelId2Models = make(map[int][]string)
	for i := 1; i <= constant.ChannelTypeDummy; i++ {
		apiType, success := common.ChannelType2APIType(i)
		if !success || apiType == constant.APITypeAIProxyLibrary {
			continue
		}
		meta := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: i,
		}}
		adaptor := relay.GetAdaptor(apiType)
		adaptor.Init(meta)
		channelId2Models[i] = adaptor.GetModelList()
	}
	channelId2Models[constant.ChannelTypeTokenHub3D] = []string{constant.TokenHub3DModel}
	openAIModels = lo.UniqBy(openAIModels, func(m dto.OpenAIModels) string {
		return m.Id
	})
}

func enabledModelNamesForRequest(c *gin.Context, exactName string) ([]string, error) {
	// Reuse the same authenticated user snapshot as the relay.
	userGroup, ok := common.GetContextKeyType[string](c, constant.ContextKeyUserGroup)
	if !ok {
		var err error
		userGroup, err = model.GetUserGroup(c.GetInt("id"), false)
		if err != nil {
			return nil, err
		}
	}
	usingGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	if usingGroup == "" {
		usingGroup = common.GetContextKeyString(c, constant.ContextKeyTokenGroup)
		if usingGroup == "" {
			usingGroup = userGroup
		}
	}
	groups := []string{usingGroup}
	if usingGroup == "auto" {
		groups = service.GetUserAutoGroup(userGroup)
	}
	return model.EnabledModelNames(c.Request.Context(), groups, exactName)
}

// The static provider catalog only supplies display metadata. Both discovery
// endpoints require a live group mapping, token access and billing visibility.
func visibleModelsForRequest(c *gin.Context, exactName string) ([]dto.OpenAIModels, error) {
	acceptUnset := operation_setting.SelfUseModeEnabled
	if userID := c.GetInt("id"); !acceptUnset && userID > 0 {
		settings, ok := common.GetContextKeyType[dto.UserSetting](c, constant.ContextKeyUserSetting)
		if !ok {
			var err error
			settings, err = model.GetUserSetting(userID, false)
			if err != nil {
				return nil, err
			}
		}
		acceptUnset = settings.AcceptUnsetRatioModel
	}
	names, err := enabledModelNamesForRequest(c, exactName)
	if err != nil {
		return nil, err
	}
	limited := common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled)
	limits, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
	visible := make([]dto.OpenAIModels, 0)
	for _, name := range names {
		if strings.TrimSpace(name) == "" || (exactName != "" && name != exactName) {
			continue
		}
		if limited {
			if _, allowed := limits[ratio_setting.FormatMatchingModelName(name)]; !allowed {
				continue
			}
		}
		if !acceptUnset && !helper.HasModelBillingConfig(name) {
			continue
		}
		info, ok := openAIModelsMap[name]
		if !ok {
			info = dto.OpenAIModels{Id: name, Object: "model", Created: 1626777600, OwnedBy: "custom"}
		}
		info.SupportedEndpointTypes = model.GetModelSupportEndpointTypes(name)
		visible = append(visible, info)
	}
	return visible, nil
}

func anthropicModel(info dto.OpenAIModels) dto.AnthropicModel {
	return dto.AnthropicModel{
		ID:          info.Id,
		CreatedAt:   time.Unix(int64(info.Created), 0).UTC().Format(time.RFC3339),
		DisplayName: info.Id,
		Type:        "model",
	}
}

func modelDiscoveryUnavailable(c *gin.Context, modelType int) {
	message := i18n.T(c, i18n.MsgDatabaseError)
	switch modelType {
	case constant.ChannelTypeAnthropic:
		c.JSON(http.StatusInternalServerError, gin.H{"type": "error", "error": types.ClaudeError{
			Type: "api_error", Message: message, Code: types.ErrorCodeQueryDataError,
		}})
	case constant.ChannelTypeGemini:
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{
			"code": http.StatusInternalServerError, "status": "INTERNAL", "message": message,
		}})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": types.OpenAIError{
			Type: "server_error", Message: message, Code: types.ErrorCodeQueryDataError,
		}})
	}
}

func ListModels(c *gin.Context, modelType int) {
	c.Header("Cache-Control", "no-store")
	userOpenAiModels, err := visibleModelsForRequest(c, "")
	if err != nil {
		modelDiscoveryUnavailable(c, modelType)
		return
	}
	switch modelType {
	case constant.ChannelTypeAnthropic:
		useranthropicModels := make([]dto.AnthropicModel, len(userOpenAiModels))
		for i, info := range userOpenAiModels {
			useranthropicModels[i] = anthropicModel(info)
		}
		var firstID, lastID *string
		if len(useranthropicModels) > 0 {
			firstID = &useranthropicModels[0].ID
			lastID = &useranthropicModels[len(useranthropicModels)-1].ID
		}
		c.JSON(200, gin.H{
			"data":     useranthropicModels,
			"first_id": firstID,
			"has_more": false,
			"last_id":  lastID,
		})
	case constant.ChannelTypeGemini:
		userGeminiModels := make([]dto.GeminiModel, len(userOpenAiModels))
		for i, model := range userOpenAiModels {
			userGeminiModels[i] = dto.GeminiModel{
				Name:        model.Id,
				DisplayName: model.Id,
			}
		}
		c.JSON(200, gin.H{
			"models":        userGeminiModels,
			"nextPageToken": nil,
		})
	default:
		c.JSON(200, gin.H{
			"success": true,
			"data":    userOpenAiModels,
			"object":  "list",
		})
	}
}

func ChannelListModels(c *gin.Context) {
	c.JSON(200, gin.H{
		"success": true,
		"data":    openAIModels,
	})
}

func DashboardListModels(c *gin.Context) {
	c.JSON(200, gin.H{
		"success": true,
		"data":    channelId2Models,
	})
}

func EnabledListModels(c *gin.Context) {
	c.JSON(200, gin.H{
		"success": true,
		"data":    model.GetEnabledModels(),
	})
}

func RetrieveModel(c *gin.Context, modelType int) {
	c.Header("Cache-Control", "no-store")
	name := strings.TrimPrefix(c.Param("model"), "/")
	if strings.TrimSpace(name) == "" {
		middleware.AbortModelNotOffered(c)
		return
	}
	visible, err := visibleModelsForRequest(c, name)
	if err != nil {
		modelDiscoveryUnavailable(c, modelType)
		return
	}
	if len(visible) == 0 {
		middleware.AbortModelNotOffered(c)
		return
	}
	info := visible[0]
	switch modelType {
	case constant.ChannelTypeAnthropic:
		c.JSON(http.StatusOK, anthropicModel(info))
	case constant.ChannelTypeGemini:
		c.JSON(http.StatusOK, dto.GeminiModel{Name: info.Id, DisplayName: info.Id})
	default:
		c.JSON(http.StatusOK, info)
	}
}
