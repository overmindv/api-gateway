package graphql

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/overmindv/api-gateway/internal/client/rating"
	"github.com/overmindv/api-gateway/internal/graphql/model"
	"github.com/overmindv/api-gateway/internal/middleware"
)

func (r *queryResolver) Leaderboard(ctx context.Context, mode model.RatingMode, limit int, cursor *string) (*model.RatingLeaderboardPage, error) {
	after, err := ratingPage(limit, cursor)
	if err != nil {
		return nil, err
	}
	if r.Rating == nil {
		return nil, rating.ErrUnavailable
	}
	page, err := r.Rating.Leaderboard(ctx, strings.ToLower(mode.String()), limit, after)
	if err != nil {
		return nil, ratingReadError(err)
	}
	entries := make([]*model.RatingLeaderboardEntry, 0, len(page.Entries))
	for _, score := range page.Entries {
		entries = append(entries, &model.RatingLeaderboardEntry{
			UserID:      score.UserID,
			DisplayName: score.DisplayName,
			Points:      score.Points,
		})
	}

	return &model.RatingLeaderboardPage{
		Entries:    entries,
		NextCursor: page.NextCursor,
	}, nil
}

func (r *queryResolver) MyRating(ctx context.Context) (*model.MyRating, error) {
	actor, err := middleware.RequireAuth(ctx)
	if err != nil {
		return nil, err
	}
	if r.Rating == nil {
		return nil, rating.ErrUnavailable
	}
	balance, err := r.Rating.MyRating(ctx, actor.UserID)
	if err != nil {
		return nil, ratingReadError(err)
	}

	return &model.MyRating{
		Total:        balance.Total,
		Learning:     balance.Learning,
		Contribution: balance.Contribution,
	}, nil
}

func (r *queryResolver) ScoreHistory(ctx context.Context, limit int, cursor *string) (*model.ScoreHistoryPage, error) {
	actor, err := middleware.RequireAuth(ctx)
	if err != nil {
		return nil, err
	}
	after, err := ratingPage(limit, cursor)
	if err != nil {
		return nil, err
	}
	if r.Rating == nil {
		return nil, rating.ErrUnavailable
	}
	page, err := r.Rating.History(ctx, actor.UserID, limit, after)
	if err != nil {
		return nil, ratingReadError(err)
	}
	entries := make([]*model.ScoreHistoryEntry, 0, len(page.Entries))
	for _, entry := range page.Entries {
		track := model.RatingMode(strings.ToUpper(entry.Track))
		if track != model.RatingModeLearning && track != model.RatingModeContribution {
			return nil, rating.ErrUnavailable
		}
		entries = append(entries, &model.ScoreHistoryEntry{
			ID:         entry.ID,
			Track:      track,
			Reason:     entry.Reason,
			Points:     entry.Points,
			OccurredAt: entry.OccurredAt.Format(time.RFC3339Nano),
		})
	}

	return &model.ScoreHistoryPage{
		Entries:    entries,
		NextCursor: page.NextCursor,
	}, nil
}

func ratingPage(limit int, cursor *string) (string, error) {
	if limit < 1 || limit > 50 || (cursor != nil && len(*cursor) > 512) {
		return "", rating.ErrInvalidPage
	}
	if cursor == nil {
		return "", nil
	}

	return *cursor, nil
}

func ratingReadError(err error) error {
	if errors.Is(err, rating.ErrInvalidPage) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	return rating.ErrUnavailable
}
