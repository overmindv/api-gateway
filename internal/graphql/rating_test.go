package graphql

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/overmindv/api-gateway/internal/client/rating"
)

func TestRatingQueriesRespectOwnerAndPublicProjection(t *testing.T) {
	t.Parallel()
	const owner = "718ac78b-62bc-4f3c-badb-a7ac8e269b70"
	const serviceToken = "rating-gateway-fixture"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+serviceToken {
			t.Errorf("wrong service authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/leaderboard":
			if r.URL.Query().Get("cursor") == "invalid" {
				w.Header().Del("Content-Type")
				http.Error(w, "Invalid leaderboard page", http.StatusBadRequest)

				return
			}
			if r.Header.Get("X-User-ID") != "" || r.URL.Query().Get("mode") != "learning" {
				t.Errorf("unexpected public request: %v", r.URL)
			}
			_, _ = fmt.Fprint(w, `{"entries":[]}`)
		case "/v1/me/rating":
			if r.Header.Get("X-User-ID") != owner {
				t.Errorf("not the verified owner")
			}
			_, _ = fmt.Fprint(w, `{"total":2147483653,"learning":2147483648,"contribution":5}`)
		case "/v1/me/ledger":
			if r.Header.Get("X-User-ID") != owner || r.URL.Query().Get("cursor") != "page+" {
				t.Errorf("wrong private page scope")
			}
			_, _ = fmt.Fprint(w, `{"entries":[{"id":"row","track":"contribution","reason":"edit_confirmed","points":5,"occurredAt":"2026-12-10T00:00:00Z"}],"nextCursor":"abc"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer upstream.Close()
	client := rating.New(upstream.URL, serviceToken, time.Second, slog.Default())
	handler := HandlerWithRecommendationsAndMetrics(nil, nil, nil, nil, nil, nil, nil, slog.Default(), nil, HandlerOptions{
		Rating: client,
	})
	public := learnerGraphQLRequest(t, handler, `{"query":"{ leaderboard(mode:LEARNING) { entries { displayName } nextCursor } }"}`, "")
	if !strings.Contains(public, `"entries":[]`) {
		t.Fatalf("public empty board: %s", public)
	}
	invalid := learnerGraphQLRequest(t, handler, `{"query":"{ leaderboard(cursor:\"invalid\") { nextCursor } }"}`, "")
	if !strings.Contains(invalid, `"code":"INVALID_ARGUMENT"`) {
		t.Fatalf("invalid cursor did not preserve the error category: %s", invalid)
	}
	private := learnerGraphQLRequest(t, handler, `{"query":"{ myRating { total contribution } scoreHistory(cursor:\"page+\") { entries { reason points } nextCursor } }"}`, owner)
	for _, field := range []string{`"total":2147483653`, `"contribution":5`, `"reason":"edit_confirmed"`, `"nextCursor":"abc"`} {
		if !strings.Contains(private, field) {
			t.Fatalf("missing %s: %s", field, private)
		}
	}
	anonymous := learnerGraphQLRequest(t, handler, `{"query":"{ scoreHistory { entries { id } } }"}`, "")
	if !strings.Contains(anonymous, `"code":"UNAUTHENTICATED"`) {
		t.Fatalf("anonymous ledger: %s", anonymous)
	}
	cross := learnerGraphQLRequest(t, handler, `{"query":"{ scoreHistory(userId:\"somebody-else\") { entries { id } } }"}`, owner)
	if !strings.Contains(cross, `"errors"`) || strings.Contains(cross, `"id":"row"`) {
		t.Fatalf("external user selector: %s", cross)
	}
}
