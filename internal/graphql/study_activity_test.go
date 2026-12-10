package graphql

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/overmindv/api-gateway/internal/client/recommendations"
)

func TestCaptureStudyActivityKeepsTheVerifiedActorAndStableEvent(t *testing.T) {
	t.Parallel()
	actor := "00000000-0000-0000-0000-000000000001"
	event := "00000000-0000-0000-0000-000000000002"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if r.Method != http.MethodPost || r.URL.Path != "/v1/learner/study-activity" ||
			r.Header.Get("Authorization") != "Bearer study-fixture" || r.Header.Get("X-User-ID") != actor ||
			json.NewDecoder(r.Body).Decode(&body) != nil || body["client_event_id"] != event || body["kind"] != "heartbeat" ||
			body["resource_kind"] != "content" || body["duration_seconds"] != float64(20) || body["actor"] != nil {
			t.Errorf("wrong activity actor or body")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"client_event_id":"%s","accepted_seconds":20,"trust":"self_reported"}`, event)
	}))
	defer upstream.Close()
	client := recommendations.New(upstream.URL, "study-fixture", time.Second, slog.Default())
	handler := HandlerWithRecommendationsAndMetrics(nil, nil, nil, nil, nil, nil, client, slog.Default(), nil)
	mutation := fmt.Sprintf(`mutation { captureStudyActivity(input: {clientEventId:"%s",sessionId:"session",resourceKind:CONTENT,resourceId:"r",resourceRevisionId:"v",kind:HEARTBEAT,occurredAt:"2026-12-10T00:00:00Z",durationSeconds:20,visible:true,active:true}) { clientEventId acceptedSeconds } }`, event)
	body, err := json.Marshal(struct {
		Query string `json:"query"`
	}{
		Query: mutation,
	})
	if err != nil {
		t.Fatal(err)
	}
	query := string(body)
	result := learnerGraphQLRequest(t, handler, query, actor)
	if !strings.Contains(result, `"acceptedSeconds":20`) {
		t.Fatalf("activity result: %s", result)
	}
	denied := learnerGraphQLRequest(t, handler, query, "")
	if !strings.Contains(denied, `"code":"UNAUTHENTICATED"`) {
		t.Fatalf("anonymous activity: %s", denied)
	}
}
