package service

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

var tokenHub3DErrorCode = regexp.MustCompile(`^(?:[0-9]{6}|[A-Z][A-Za-z0-9]{0,39}(?:\.[A-Z][A-Za-z0-9]{0,39}){1,3})$`)

func tokenHub3DErrorDetails(header http.Header, body []byte) map[string]string {
	details := make(map[string]string, 2)
	fields := gjson.GetManyBytes(body, "error.code", "code", "request_id")
	for _, field := range fields[:2] {
		if code := field.String(); len(code) <= 96 && tokenHub3DErrorCode.MatchString(code) {
			details["upstream_code"] = code
			break
		}
	}
	for _, id := range []string{fields[2].Str, header.Get("X-Request-ID")} {
		if len(id) == 36 && uuid.Validate(id) == nil {
			details["upstream_request_id"] = id
			break
		}
	}
	return details
}

// TokenHub3DSubmitError preserves only the provider's diagnostic identifiers.
func TokenHub3DSubmitError(resp *http.Response, body []byte) *dto.TaskError {
	details := tokenHub3DErrorDetails(resp.Header, body)
	status := resp.StatusCode
	code := "tokenhub_3d_submit_failed"
	message := "TokenHub did not acknowledge the 3D submission"
	if status >= 200 && status < 300 {
		code = "invalid_upstream_response"
	}
	if status < 400 || status > 599 {
		status = http.StatusBadGateway
	}
	switch details["upstream_code"] {
	case "401007":
		message = "The TokenHub inference service has no free trial or enabled pay-as-you-go"
	case "401008":
		message = "The TokenHub inference service has exhausted its free trial quota"
	case "403002":
		message = "The TokenHub API key cannot access this model"
	case "403004":
		message = "The TokenHub account has an insufficient balance"
	}
	taskErr := TaskErrorWrapper(errors.New(message), code, status)
	if len(details) > 0 {
		taskErr.Data = details
	}
	taskErr.SkipRetry = true
	return taskErr
}

func tokenHub3DPollError(reason string, details map[string]string) error {
	code, id := details["upstream_code"], details["upstream_request_id"]
	if code == "" && id == "" {
		return errors.New(reason)
	}
	return fmt.Errorf("%s (code=%q, request_id=%q)", reason, code, id)
}

func tokenHub3DTaskKey(ch *model.Channel, fingerprint string) (string, error) {
	unavailable := errors.New("the original TokenHub 3D task credential is unavailable")
	if ch.Type != constant.ChannelTypeTokenHub3D || ch.Status != common.ChannelStatusEnabled || fingerprint == "" {
		return "", unavailable
	}
	if !ch.ChannelInfo.IsMultiKey {
		if ch.Key != "" && model.TokenHub3DKeyFingerprint(ch.Key) == fingerprint {
			return ch.Key, nil
		}
		return "", unavailable
	}
	lock := model.GetChannelPollingLock(ch.Id)
	lock.Lock()
	defer lock.Unlock()
	for index, key := range ch.GetKeys() {
		status, exists := ch.ChannelInfo.MultiKeyStatusList[index]
		if key != "" && (!exists || status == common.ChannelStatusEnabled) && model.TokenHub3DKeyFingerprint(key) == fingerprint {
			return key, nil
		}
	}
	return "", unavailable
}

func normalizeTokenHub3DPoll(task *model.Task, resp *http.Response, body []byte) ([]byte, error) {
	if len(body) > constant.TokenHub3DResponseLimit {
		return nil, errors.New("TokenHub 3D query response is too large")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, tokenHub3DPollError(fmt.Sprintf("TokenHub 3D query returned HTTP %d", resp.StatusCode), tokenHub3DErrorDetails(resp.Header, body))
	}
	job, err := dto.ParseTokenHub3DJob(body, false)
	if err != nil {
		return nil, tokenHub3DPollError(err.Error(), tokenHub3DErrorDetails(resp.Header, body))
	}
	if job.ID != "" && job.ID != task.GetUpstreamTaskID() {
		return nil, errors.New("TokenHub returned a different 3D task")
	}
	if job.Status == "failed" {
		details := tokenHub3DErrorDetails(resp.Header, body)
		// An HTTP 200 lookup error does not describe the tracked job's status.
		if details["upstream_code"] == "FailedOperation.JobNotFound" {
			return nil, tokenHub3DPollError("TokenHub 3D lookup could not find the original task", details)
		}
	}
	job.ID = task.TaskID
	if job.Status != "completed" {
		job.Data = nil
	}
	return common.Marshal(job)
}
