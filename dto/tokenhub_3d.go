package dto

import (
	"errors"
	"net/url"

	"github.com/QuantumNous/new-api/common"
)

type TokenHub3DJob struct {
	ID          string            `json:"id,omitempty"`
	RequestID   string            `json:"request_id,omitempty"`
	Object      string            `json:"object"`
	Status      string            `json:"status"`
	CreatedAt   int64             `json:"created_at,omitempty"`
	CompletedAt int64             `json:"completed_at,omitempty"`
	Data        []TokenHub3DAsset `json:"data,omitempty"`
}

type TokenHub3DAsset struct {
	Type            string `json:"type"`
	URL             string `json:"url"`
	PreviewImageURL string `json:"preview_image_url,omitempty"`
}

// ParseTokenHub3DJob admits only the documented status and output shape. The
// upstream may omit the ID in a query response.
func ParseTokenHub3DJob(data []byte, submit bool) (TokenHub3DJob, error) {
	var job TokenHub3DJob
	if common.Unmarshal(data, &job) != nil || job.Object != "3d_job" || len(job.ID) > 128 ||
		(submit && job.ID == "") || (!submit && job.Status == "completed" && len(job.Data) == 0) {
		return job, errors.New("invalid TokenHub 3D task envelope")
	}
	switch job.Status {
	case "queued", "in_progress", "completed", "failed":
	default:
		return job, errors.New("unknown TokenHub 3D task status")
	}
	for _, asset := range job.Data {
		if asset.Type == "" || !TokenHub3DHTTPURL(asset.URL) || (asset.PreviewImageURL != "" && !TokenHub3DHTTPURL(asset.PreviewImageURL)) {
			return job, errors.New("invalid TokenHub 3D task artifact")
		}
	}
	return job, nil
}

func TokenHub3DHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}
