package api

import (
	"context"
	"encoding/json"
	"net/http"
)

// SubmissionRequest is a URL to analyze. Empty fields use the API defaults.
type SubmissionRequest struct {
	URL         string            `json:"url"`
	Access      string            `json:"access,omitempty"`
	RunTime     int               `json:"run_time,omitempty"`
	UserAgent   string            `json:"useragent,omitempty"`
	DeviceType  string            `json:"device_type,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Meta        map[string]string `json:"meta,omitempty"`
	SanitizeURL *bool             `json:"sanitize_url,omitempty"`
}

// Submission statuses. Done and failed are final.
const (
	StatusDone   = "done"
	StatusFailed = "failed"
)

// Submit queues a URL for analysis. It is never retried: a failed call may
// still have queued the URL.
func (c *Client) Submit(ctx context.Context, request SubmissionRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, "/submissions", request)
}

// Submission returns the progress of a submission by the caller or their team.
func (c *Client) Submission(ctx context.Context, queueID string) (json.RawMessage, error) {
	return c.get(ctx, "/submissions/"+escape(queueID), nil)
}
