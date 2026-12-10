package graphql

import (
	"context"
	"strings"
	"time"

	"github.com/overmindv/api-gateway/internal/client/recommendations"
	"github.com/overmindv/api-gateway/internal/graphql/model"
	"github.com/overmindv/api-gateway/internal/middleware"
)

func (r *mutationResolver) CaptureStudyActivity(ctx context.Context, input model.StudyActivityInput) (*model.StudyActivityReceipt, error) {
	if _, err := middleware.RequireAuth(ctx); err != nil {
		return nil, err
	}
	service, ok := r.Recommendations.(recommendations.StudyActivityService)
	if !ok {
		return nil, &recommendations.Error{
			Code: codeServiceUnavailable,
		}
	}
	occurred, err := time.Parse(time.RFC3339Nano, input.OccurredAt)
	if err != nil || input.DurationSeconds < 0 || input.DurationSeconds > 30 {
		return nil, &recommendations.Error{
			Code: codeInvalidArgument,
		}
	}
	receipt, err := service.CaptureStudyActivity(ctx, recommendations.StudyActivityInput{
		ClientEventID:      input.ClientEventID,
		SessionID:          input.SessionID,
		ResourceKind:       strings.ToLower(input.ResourceKind.String()),
		ResourceID:         input.ResourceID,
		ResourceRevisionID: input.ResourceRevisionID,
		Kind:               strings.ToLower(input.Kind.String()),
		OccurredAt:         occurred,
		DurationSeconds:    input.DurationSeconds,
		Visible:            input.Visible,
		Active:             input.Active,
	})
	if err != nil {
		return nil, err
	}

	return &model.StudyActivityReceipt{
		ClientEventID:   receipt.ClientEventID,
		AcceptedSeconds: receipt.AcceptedSeconds,
	}, nil
}
