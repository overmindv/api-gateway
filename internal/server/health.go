package server

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"
)

const readinessTimeout = 2 * time.Second

func registerHealth(mux *http.ServeMux, users, tasks healthChecker) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	ready := func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		group, ctx := errgroup.WithContext(ctx)
		group.Go(func() error { return users.Health(ctx) })
		group.Go(func() error { return tasks.Health(ctx) })

		w.Header().Set("Content-Type", "application/json")
		if err := group.Wait(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}`))

			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
	mux.HandleFunc("GET /health", ready)
	mux.HandleFunc("GET /ready", ready)
}
