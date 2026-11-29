package controller

import (
	"errors"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func QueryTokenHub3D(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		ID    string `json:"id"`
		Model string `json:"model"`
	}
	if err := common.DecodeJsonStrict(http.MaxBytesReader(c.Writer, c.Request.Body, 4096), &req); err != nil || req.ID == "" || len(req.ID) > 128 {
		respondTaskError(c, service.TaskErrorWrapperLocal(errors.New("a valid 3D task id is required"), "invalid_request", http.StatusBadRequest))
		return
	}
	task, found, err := model.GetByTaskId(c.GetInt("id"), req.ID)
	if err != nil {
		respondTaskError(c, service.TaskErrorWrapperLocal(errors.New("3D task lookup is unavailable"), "task_lookup_failed", http.StatusServiceUnavailable))
		return
	}
	if !found || task.Platform != constant.TaskPlatformTokenHub3D ||
		time.Now().Unix()-task.SubmitTime >= int64((24*time.Hour)/time.Second) ||
		(req.Model != "" && req.Model != task.Properties.OriginModelName) ||
		!tokenHub3DModelAllowed(c, task.Properties.OriginModelName) {
		respondTaskError(c, service.TaskErrorWrapperLocal(errors.New("3D task is unknown or expired"), "task_not_exist", http.StatusNotFound))
		return
	}
	var job dto.TokenHub3DJob
	if common.Unmarshal(task.Data, &job) != nil {
		respondTaskError(c, service.TaskErrorWrapperLocal(errors.New("3D task data is unavailable"), "task_data_invalid", http.StatusBadGateway))
		return
	}
	job.ID = task.TaskID
	if status := task.Status.ToVideoStatus(); status != dto.VideoStatusUnknown {
		job.Status = status
	} else if job.Status == "completed" && len(job.Data) == 0 {
		// The submit receipt can precede the poll that retrieves the artifacts.
		job.Status = "in_progress"
	}
	if job.Status != "completed" {
		job.Data = nil
	}
	if task.FinishTime > 0 && job.CompletedAt == 0 {
		job.CompletedAt = task.FinishTime
	}
	c.JSON(http.StatusOK, job)
}

func tokenHub3DModelAllowed(c *gin.Context, name string) bool {
	if gift := c.GetString("saas_gift_model"); gift != "" && !model.IsSaaSGiftModel(name) {
		return false
	}
	if !common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) {
		return true
	}
	value, _ := common.GetContextKey(c, constant.ContextKeyTokenModelLimit)
	allowed, _ := value.(map[string]bool)
	_, ok := allowed[ratio_setting.FormatMatchingModelName(name)]
	return ok
}
