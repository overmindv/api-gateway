package graphql

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/overmindv/api-gateway/internal/client/users"
)

type ratingPreferenceUsers struct {
	users.UserService
	owner   string
	visible bool
}

func (stub *ratingPreferenceUsers) GetUser(_ context.Context, id string) (*users.User, error) {
	if id != stub.owner {
		return nil, &users.Error{
			Code: "PERMISSION_DENIED",
		}
	}

	return &users.User{
		ID:                 id,
		LeaderboardVisible: stub.visible,
	}, nil
}

func (stub *ratingPreferenceUsers) UpdateUser(_ context.Context, id string, input users.UpdateUserInput) (*users.User, error) {
	if id != stub.owner || input.LeaderboardVisible == nil {
		return nil, &users.Error{
			Code: "PERMISSION_DENIED",
		}
	}
	stub.visible = *input.LeaderboardVisible

	return &users.User{
		ID:                 id,
		LeaderboardVisible: stub.visible,
	}, nil
}

func TestRatingVisibilityBelongsToTheCurrentUser(t *testing.T) {
	t.Parallel()
	actor := &ratingPreferenceUsers{
		owner:   "owner",
		visible: true,
	}
	handler := HandlerWithRecommendationsAndMetrics(actor, nil, nil, nil, nil, nil, nil, slog.Default(), nil)

	read := `{"query":"{ myRatingVisibility }"}`
	write := `{"query":"mutation { setMyRatingVisibility(visible:false) }"}`
	if response := learnerGraphQLRequest(t, handler, read, actor.owner); !strings.Contains(response, `"myRatingVisibility":true`) {
		t.Fatal(response)
	}
	if response := learnerGraphQLRequest(t, handler, write, actor.owner); !strings.Contains(response, `"setMyRatingVisibility":false`) || actor.visible {
		t.Fatal(response)
	}
	if response := learnerGraphQLRequest(t, handler, read, ""); !strings.Contains(response, `"code":"UNAUTHENTICATED"`) {
		t.Fatal(response)
	}
}
