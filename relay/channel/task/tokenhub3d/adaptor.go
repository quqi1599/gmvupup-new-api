package tokenhub3d

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
)

type TaskAdaptor struct {
	taskcommon.BaseBilling
	body []byte
}

var (
	_ channel.TaskAdaptor               = (*TaskAdaptor)(nil)
	_ service.ContextTaskPollingAdaptor = (*TaskAdaptor)(nil)
)

func (*TaskAdaptor) Init(_ *relaycommon.RelayInfo) {}

func (*TaskAdaptor) GetModelList() []string { return []string{constant.TokenHub3DModel} }
func (*TaskAdaptor) GetChannelName() string { return "Tencent TokenHub 3D" }

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	if c.Request.URL.Path != constant.TokenHub3DSubmitPath || info.ChannelType != constant.ChannelTypeTokenHub3D {
		return service.TaskErrorWrapperLocal(errors.New("use the native TokenHub 3D submit endpoint and channel"), "tokenhub_3d_route_unsupported", http.StatusBadRequest)
	}
	if _, err := endpoint(info.ChannelBaseUrl, constant.TokenHub3DSubmitPath); err != nil {
		return service.TaskErrorWrapperLocal(err, "tokenhub_3d_base_url_invalid", http.StatusBadRequest)
	}
	body, err := common.GetBodyStorage(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if body.Size() > 9<<20 {
		return service.TaskErrorWrapperLocal(errors.New("3D submission body is too large"), "request_too_large", http.StatusRequestEntityTooLarge)
	}
	data, err := body.Bytes()
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if err := validateInput(data); err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	a.body = data
	info.Action = constant.TaskActionGenerate
	return nil
}

func endpoint(base, path string) (string, error) {
	if !common.TokenHub3DBaseURLAllowed(base) {
		return "", errors.New("TokenHub 3D base URL must be the official HTTPS TokenHub endpoint")
	}
	return constant.TokenHub3DBaseURL + path, nil
}

func (*TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return endpoint(info.ChannelBaseUrl, constant.TokenHub3DSubmitPath)
}

func (*TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	setHeaders(req, info.ApiKey)
	return nil
}

func setHeaders(req *http.Request, key string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
}

func (a *TaskAdaptor) BuildRequestBody(_ *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	if info.UpstreamModelName != constant.TokenHub3DModel {
		return nil, errors.New("TokenHub 3D channel must map to hy-3d-3.6")
	}
	data, err := sjson.SetBytes(a.body, "model", info.UpstreamModelName)
	return bytes.NewReader(data), err
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	// There is no documented submit idempotency key. Never replay a dispatched 3D job.
	info.MarkUpstreamRequestMayHaveBeenAccepted()
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (*TaskAdaptor) DoResponse(_ *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (string, []byte, *dto.TaskError) {
	if resp == nil || resp.Body == nil {
		return "", nil, service.TaskErrorWrapper(errors.New("missing TokenHub 3D submission response"), "invalid_upstream_response", http.StatusBadGateway)
	}
	defer service.CloseResponseBodyGracefully(resp)
	data, err := io.ReadAll(io.LimitReader(resp.Body, constant.TokenHub3DResponseLimit+1))
	if err != nil || len(data) > constant.TokenHub3DResponseLimit {
		data = nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, service.TokenHub3DSubmitError(resp, data)
	}
	job, err := dto.ParseTokenHub3DJob(data, true)
	if err != nil {
		return "", nil, service.TokenHub3DSubmitError(resp, data)
	}
	upstreamID := job.ID
	job.ID = info.PublicTaskID
	stored, err := common.Marshal(job)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "invalid_upstream_response", http.StatusBadGateway)
	}
	// The controller sends this receipt only after the task has been saved.
	return upstreamID, stored, nil
}

func (a *TaskAdaptor) FetchTask(base, key string, body map[string]any, proxy string) (*http.Response, error) {
	return taskcommon.DoLegacyPollingRequest(func(ctx context.Context) (*http.Response, error) {
		return a.FetchTaskContext(ctx, base, key, body, proxy)
	})
}

func (*TaskAdaptor) FetchTaskContext(ctx context.Context, base, key string, body map[string]any, proxy string) (*http.Response, error) {
	id, ok := body["task_id"].(string)
	if !ok || id == "" || strings.TrimSpace(key) == "" {
		return nil, errors.New("missing bound TokenHub 3D task or credential")
	}
	target, err := endpoint(base, constant.TokenHub3DQueryPath)
	if err != nil {
		return nil, err
	}
	payload, err := common.Marshal(map[string]string{"id": id, "model": constant.TokenHub3DModel})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	setHeaders(req, key)
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, err
	}
	direct := *client
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return direct.Do(req)
}

func (*TaskAdaptor) ParseTaskResult(data []byte) (*relaycommon.TaskInfo, error) {
	job, err := dto.ParseTokenHub3DJob(data, false)
	if err != nil {
		return nil, err
	}
	info := &relaycommon.TaskInfo{}
	switch job.Status {
	case "queued":
		info.Status = model.TaskStatusQueued
	case "in_progress":
		info.Status = model.TaskStatusInProgress
	case "completed":
		info.Status = model.TaskStatusSuccess
		info.Url = job.Data[0].URL
	case "failed":
		info.Status = model.TaskStatusFailure
		info.Reason = "TokenHub 3D task failed"
	}
	return info, nil
}
