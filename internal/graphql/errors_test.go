package graphql

import (
	"errors"
	"testing"

	"github.com/overmindv/api-gateway/internal/apperror"
	"github.com/overmindv/api-gateway/internal/client/tasks"
	"github.com/overmindv/api-gateway/internal/client/users"
)

func TestErrorCodeAndMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		code string
	}{
		{
			name: "auth",
			err:  apperror.ErrUnauthenticated,
			code: "UNAUTHENTICATED",
		},
		{
			name: "upstream",
			err: &users.Error{
				Code:    "NOT_FOUND",
				Message: "missing",
			},
			code: "NOT_FOUND",
		},
		{
			name: "tasks",
			err: &tasks.Error{
				Code:    "IDEMPOTENCY_KEY_CONFLICT",
				Message: "conflict",
			},
			code: "IDEMPOTENCY_KEY_CONFLICT",
		},
		{
			name: "internal",
			err:  errors.New("details"),
			code: "INTERNAL_SERVER_ERROR",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			code, _ := errorCodeAndMessage(test.err)
			if code != test.code {
				t.Fatalf("code = %q", code)
			}
		})
	}
}
