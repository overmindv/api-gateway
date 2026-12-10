package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/overmindv/api-gateway/internal/client/tasks"
	"github.com/overmindv/api-gateway/internal/config"
	"github.com/overmindv/api-gateway/internal/graphql"
	"github.com/overmindv/api-gateway/internal/middleware"
)

type testHealth func(context.Context) error

func (h testHealth) Health(ctx context.Context) error { return h(ctx) }

type testTaskHealth struct {
	tasks.Service
	testHealth
}

func (h testTaskHealth) Health(ctx context.Context) error { return h.testHealth(ctx) }

func TestGatewayHealthUsesOnlyCoreDependencies(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		path  string
		ready bool
		want  int
	}{
		{
			name: "liveness independent of users",
			path: "/healthz",
			want: http.StatusOK,
		},
		{
			name: "readiness requires users",
			path: "/ready",
			want: http.StatusServiceUnavailable,
		},
		{
			name:  "readiness ignores optional services",
			path:  "/ready",
			ready: true,
			want:  http.StatusOK,
		},
		{
			name: "legacy health is readiness",
			path: "/health",
			want: http.StatusServiceUnavailable,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			usersHealth := testHealth(func(context.Context) error {
				if !test.ready {
					return errors.New("unavailable")
				}

				return nil
			})
			tasksHealth := testTaskHealth{
				testHealth: func(context.Context) error { return nil },
			}
			srv := NewWithServices(config.HTTP{}, nil, nil, tasksHealth, nil, nil, nil, nil,
				usersHealth, middleware.NewJWTAuthenticator("fixture", "", nil), false,
				log, log, graphql.HandlerOptions{})
			recorder := httptest.NewRecorder()
			srv.http.Handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, nil))
			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}
