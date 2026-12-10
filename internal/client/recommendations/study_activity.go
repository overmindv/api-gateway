package recommendations

import (
	"context"
	"net/http"
	"time"
)

type StudyActivityInput struct {
	ClientEventID      string    `json:"client_event_id"`
	SessionID          string    `json:"session_id"`
	ResourceKind       string    `json:"resource_kind"`
	ResourceID         string    `json:"resource_id"`
	ResourceRevisionID string    `json:"resource_revision_id"`
	Kind               string    `json:"kind"`
	OccurredAt         time.Time `json:"occurred_at"`
	DurationSeconds    int       `json:"duration_seconds"`
	Visible            bool      `json:"visible"`
	Active             bool      `json:"active"`
}

type StudyActivityReceipt struct {
	ClientEventID   string `json:"client_event_id"`
	AcceptedSeconds int    `json:"accepted_seconds"`
}

type StudyActivityService interface {
	CaptureStudyActivity(context.Context, StudyActivityInput) (StudyActivityReceipt, error)
}

func (c *Client) CaptureStudyActivity(ctx context.Context, input StudyActivityInput) (StudyActivityReceipt, error) {
	return learnerCall[StudyActivityReceipt](c, ctx, http.MethodPost, "/v1/learner/study-activity", input)
}
