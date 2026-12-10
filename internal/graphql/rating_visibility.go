package graphql

import (
	"context"

	"github.com/overmindv/api-gateway/internal/client/users"
	"github.com/overmindv/api-gateway/internal/middleware"
)

func (r *queryResolver) MyRatingVisibility(ctx context.Context) (bool, error) {
	actor, err := middleware.RequireAuth(ctx)
	if err != nil {
		return false, err
	}
	user, err := r.Resolver.Users.GetUser(ctx, actor.UserID)
	if err != nil {
		return false, err
	}
	if user == nil {
		return false, &users.Error{
			Code: codeServiceUnavailable,
		}
	}

	return user.LeaderboardVisible, nil
}

func (r *mutationResolver) SetMyRatingVisibility(ctx context.Context, visible bool) (bool, error) {
	actor, err := middleware.RequireAuth(ctx)
	if err != nil {
		return false, err
	}
	user, err := r.Users.UpdateUser(ctx, actor.UserID, users.UpdateUserInput{
		LeaderboardVisible: &visible,
	})
	if err != nil {
		return false, err
	}
	if user == nil {
		return false, &users.Error{
			Code: codeServiceUnavailable,
		}
	}

	return user.LeaderboardVisible, nil
}
