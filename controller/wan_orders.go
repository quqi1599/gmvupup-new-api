package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const wanOrderContextKey = "wan_order_claim"

var wanClientKey = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,128}$`)

type wanTask struct {
	ID             string `json:"id"`
	Object         string `json:"object"`
	Model          string `json:"model"`
	Status         string `json:"status"`
	Progress       int    `json:"progress"`
	CreatedAt      int64  `json:"created_at"`
	CompletedAt    int64  `json:"completed_at"`
	Action         string `json:"action"`
	Quota          int    `json:"quota"`
	Downloadable   bool   `json:"downloadable"`
	IdempotencyKey string `json:"idempotency_key"`
	RejectedStatus int    `json:"rejected_status,omitempty"`
}

func wanOrderError(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": msg}})
}

func wanOrderAccess(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if c.GetInt("id") <= 0 || c.GetInt("token_id") <= 0 {
		wanOrderError(c, 401, "unauthorized", "A valid API key is required")
		return false
	}
	if common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) {
		limits, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
		if !middleware.TokenModelLimitAllows(limits, "happywan") {
			wanOrderError(c, 403, "forbidden", "This API key cannot access HappyWan")
			return false
		}
	}
	return true
}

func wanTaskView(t *model.Task, key string) wanTask {
	v := t.ToOpenAIVideo()
	return wanTask{
		ID: t.TaskID, Object: "video", Model: "happywan",
		Status: v.Status, Progress: v.Progress,
		CreatedAt: t.SubmitTime, CompletedAt: t.FinishTime,
		Action: t.Action, Quota: t.Quota,
		Downloadable:   t.Status == model.TaskStatusSuccess,
		IdempotencyKey: key,
	}
}

func wanOrderView(ctx context.Context, o *model.WanOrder) (wanTask, error) {
	rows, _, err := model.WanTasks(ctx, o.UserID, o.TokenID, o.TaskID, 0, 1)
	if err != nil {
		return wanTask{}, err
	}
	if len(rows) == 0 {
		status := "unknown"
		if o.RejectedStatus != 0 {
			status = "failed"
		}
		return wanTask{Object: "video", Model: "happywan", Status: status, CreatedAt: o.CreatedAt, IdempotencyKey: o.ClientKey, RejectedStatus: o.RejectedStatus}, nil
	}
	return wanTaskView(&rows[0], o.ClientKey), nil
}

func replayWanOrder(c *gin.Context, input, saved *model.WanOrder) {
	if saved.TokenID != input.TokenID || saved.ClientKey != input.ClientKey || saved.BodyHash != input.BodyHash {
		wanOrderError(c, 409, "idempotency_conflict", "This idempotency key is already in use")
		return
	}
	view, err := wanOrderView(c.Request.Context(), saved)
	if err != nil {
		wanOrderError(c, 503, "wan_order_unavailable", "Could not read the existing order")
		return
	}
	code := http.StatusOK
	if view.ID == "" {
		code = http.StatusAccepted
	}
	c.Header("Idempotency-Replayed", "true")
	if view.RejectedStatus != 0 {
		wanOrderError(c, view.RejectedStatus, "wan_order_rejected", "The original video submission was rejected")
		return
	}
	c.AbortWithStatusJSON(code, view)
}

// WanIdempotency only handles the HappyWan JSON protocol. Known orders may
// be recovered even when the original media URL or route has since expired.
func WanIdempotency(c *gin.Context) {
	key := c.GetHeader("Idempotency-Key")
	if key == "" || c.ContentType() != gin.MIMEJSON {
		return
	}
	var header struct {
		Model string `json:"model"`
	}
	if err := common.UnmarshalBodyReusableNoCopy(c, &header); err != nil {
		// Keep the existing router's body error response, including oversized bodies.
		return
	}
	if header.Model != "happywan" || !wanOrderAccess(c) {
		return
	}
	if !wanClientKey.MatchString(key) || len(c.Request.Header.Values("Idempotency-Key")) != 1 {
		wanOrderError(c, 400, "invalid_idempotency_key", "Use a single idempotency key with 1 to 128 letters, numbers, dots, underscores, colons or hyphens")
		return
	}
	body, err := common.GetBodyStorage(c)
	if err != nil {
		wanOrderError(c, 400, "invalid_body", "Could not read request")
		return
	}
	reader, err := body.NewReader()
	if err != nil {
		wanOrderError(c, 400, "invalid_body", "Could not read request")
		return
	}
	digest := sha256.New()
	_, err = io.Copy(digest, reader)
	_ = reader.Close()
	if err != nil {
		wanOrderError(c, 400, "invalid_body", "Could not read request")
		return
	}
	o := model.NewWanOrder(c.GetInt("id"), c.GetInt("token_id"), key)
	o.BodyHash = fmt.Sprintf("%x", digest.Sum(nil))
	saved, err := o.Existing(c.Request.Context())
	if err != nil {
		wanOrderError(c, 503, "wan_order_unavailable", "Could not check the video order")
		return
	}
	if saved != nil {
		replayWanOrder(c, &o, saved)
		return
	}
	// No writes before model access, admission and endpoint preparation.
	c.Set(wanOrderContextKey, &o)
}

// Only the winner may enter billing. An observer disconnect cannot cancel
// upstream submission after this point. A bounded context still protects
// server resources when the vendor does not respond.
func beginWanSubmission(c *gin.Context, o *model.WanOrder) (func(), bool) {
	original := c.Request
	saved, owner, err := o.Reserve(original.Context())
	if err != nil {
		wanOrderError(c, 503, "wan_order_unavailable", "Could not reserve the video order")
		return nil, false
	}
	if !owner {
		replayWanOrder(c, o, saved)
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(original.Context()), defaultPluginProtocolBridgeDeps().submissionTimeout)
	c.Request = original.WithContext(ctx)
	return func() { c.Request = original; cancel() }, true
}

// Do not mark ambiguous vendor errors, timeouts or errors after acceptance
// as rejected: the client must keep checking the same reference.
func recordWanRejection(c *gin.Context, failure *dto.TaskError) {
	value, exists := c.Get(wanOrderContextKey)
	if !exists || failure.NoRetry {
		return
	}
	switch failure.StatusCode {
	case 400, 401, 403, 413, 422, 429:
	case 503:
		if !failure.LocalError || failure.Code != "get_channel_failed" {
			return
		}
	default:
		return
	}
	if err := value.(*model.WanOrder).Reject(c.Request.Context(), failure.StatusCode); err != nil {
		common.SysError(common.LogText("could not record a rejected video order"))
	}
}

// WanHistory never projects prompts, signed URLs or upstream credentials.
func WanHistory(c *gin.Context) {
	if !wanOrderAccess(c) {
		return
	}
	userID, tokenID := c.GetInt("id"), c.GetInt("token_id")
	ctx := c.Request.Context()
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		wanOrderError(c, 400, "invalid_pagination", "Check page and page_size")
		return
	}
	data := []wanTask{}
	more := false
	if key, present := c.GetQuery("idempotency_key"); present {
		if !wanClientKey.MatchString(key) {
			wanOrderError(c, 400, "invalid_idempotency_key", "Invalid idempotency key")
			return
		}
		order := model.NewWanOrder(userID, tokenID, key)
		saved, err := order.Existing(ctx)
		if err != nil {
			wanOrderError(c, 503, "wan_order_unavailable", "Could not read the video history")
			return
		}
		if saved != nil && saved.TokenID == tokenID && saved.ClientKey == key {
			view, err := wanOrderView(ctx, saved)
			if err != nil {
				wanOrderError(c, 503, "wan_order_unavailable", "Could not read the video history")
				return
			}
			data = append(data, view)
		}
	} else {
		rows, keys, err := model.WanTasks(ctx, userID, tokenID, "", (page-1)*size, size+1)
		if err != nil {
			wanOrderError(c, 503, "wan_order_unavailable", "Could not read the video history")
			return
		}
		more = len(rows) > size
		for i := 0; i < min(len(rows), size); i++ {
			data = append(data, wanTaskView(&rows[i], keys[rows[i].TaskID]))
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": data, "page": page, "page_size": size, "has_more": more})
}
