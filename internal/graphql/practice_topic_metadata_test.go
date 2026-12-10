package graphql

import (
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/overmindv/api-gateway/internal/client/entities"
)

func TestPracticePlanForwardsAndReturnsTopicLearningMetadata(t *testing.T) {
	t.Parallel()

	for _, example := range []struct {
		name     string
		metadata *entities.TopicLearningMetadata
		want     string
	}{
		{
			name: "absent",
			want: `"learningMetadata":null`,
		},
		{
			name:     "cleared",
			metadata: &entities.TopicLearningMetadata{},
			want:     `"outcomes":[]`,
		},
		{
			name: "approved pilot",
			want: `"estimatedMinutes":90`,
			metadata: &entities.TopicLearningMetadata{
				EstimatedMinutes: new(90),
				Outcomes:         []string{"Compare algorithms", "Estimate space complexity"},
			},
		},
	} {
		t.Run(example.name, func(t *testing.T) {
			t.Parallel()

			fixture := &practiceFixture{
				learningMetadata: example.metadata,
			}
			r := fixture.resolver(t)
			handler := HandlerWithRecommendationsAndMetrics(nil, r.Catalog, r.Tasks, nil, nil, nil,
				r.Recommendations, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
			query := `{ practicePlan(topicIds:["` + practiceTopic + `"],minutes:30,sessionCount:3) {
				totalMinutes topicInsights { topicId learningMetadata { estimatedMinutes outcomes } }
			} }`
			body := practiceOperationRequest(t, handler, query, "", nil)
			if strings.Contains(body, `"errors"`) || !strings.Contains(body, example.want) ||
				!strings.Contains(body, `"totalMinutes":10`) {
				t.Fatal("topic learning metadata mapping failed", body)
			}
			if len(fixture.input.Topics) != 2 {
				t.Fatal("missing selected topic or prerequisite")
			}
			for _, topic := range fixture.input.Topics {
				metadata := topic.LearningMetadata
				if example.metadata == nil {
					if metadata != nil {
						t.Error("absent catalog metadata was invented")
					}

					continue
				}
				if metadata == nil || !reflect.DeepEqual(metadata.EstimatedMinutes, example.metadata.EstimatedMinutes) ||
					!reflect.DeepEqual(metadata.Outcomes, example.metadata.Outcomes) {
					t.Error("planner did not receive the catalog metadata")
				}
			}
		})
	}
}

func TestPracticePlanDoesNotForwardInactiveTopicLearningMetadata(t *testing.T) {
	t.Parallel()

	fixture := &practiceFixture{
		inactive: true,
		learningMetadata: &entities.TopicLearningMetadata{
			Outcomes: []string{"Private unpublished outcome"},
		},
	}
	r := fixture.resolver(t)
	if _, err := r.PracticePlan(practiceContext(), []string{practiceTopic}, 30, nil, nil); err == nil {
		t.Fatal("inactive topic reached the planner")
	}
	if fixture.recommendationCalls != 0 {
		t.Error("private learning metadata reached recommendations")
	}
}
