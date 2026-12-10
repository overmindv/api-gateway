package httpx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestDependencyTransportRetriesOnlySafeRead(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		method string
		want   int
	}{
		{
			method: http.MethodGet,
			want:   2,
		},
		{
			method: http.MethodPost,
			want:   1,
		},
	} {
		t.Run(test.method, func(t *testing.T) {
			t.Parallel()
			calls := 0
			base := roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				status := http.StatusServiceUnavailable
				if calls > 1 {
					status = http.StatusOK
				}

				return &http.Response{
					StatusCode: status,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			})
			transport := newDependencyTransport("fixture", base, 1)
			request, err := http.NewRequestWithContext(t.Context(), test.method, "http://service", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := transport.RoundTrip(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if calls != test.want {
				t.Fatalf("calls = %d, want %d", calls, test.want)
			}
		})
	}
}

func TestDependencyTransportBoundsPendingResponses(t *testing.T) {
	t.Parallel()
	calls := 0
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++

		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})
	transport := newDependencyTransport("fixture", base, 1)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://service", nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Millisecond)
	defer cancel()
	if _, waitErr := transport.RoundTrip(request.WithContext(ctx)); !errors.Is(waitErr, context.DeadlineExceeded) {
		t.Fatalf("waiting request error = %v", waitErr)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	probe, err := transport.RoundTrip(request.WithContext(WithHealthProbe(t.Context())))
	if err != nil {
		t.Fatal(err)
	}
	_ = probe.Body.Close()
	_ = first.Body.Close()
	next, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = next.Body.Close()
}

func TestDependencyTransportCreatesSafeChildSpan(t *testing.T) {
	t.Parallel()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	tracer := provider.Tracer("fixture")
	ctx, parent := tracer.Start(t.Context(), "gateway")
	defer parent.End()

	var propagated trace.SpanContext
	base := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		propagated = trace.SpanContextFromContext(propagation.TraceContext{}.Extract(
			t.Context(), propagation.HeaderCarrier(request.Header)))

		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})
	transport := newDependencyTransport("tasks", base, 1)
	transport.tracer = tracer
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://service/task?title=test-private", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer test-private")
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(recorder.Ended()) != 0 {
		t.Fatal("downstream span ended before its response closed")
	}
	_ = resp.Body.Close()

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want one downstream span", len(spans))
	}
	span := spans[0]
	if span.SpanKind() != trace.SpanKindClient || span.Parent().SpanID() != parent.SpanContext().SpanID() ||
		propagated.SpanID() != span.SpanContext().SpanID() || propagated.TraceID() != parent.SpanContext().TraceID() {
		t.Fatal("downstream span does not propagate the gateway trace")
	}
	for _, attr := range span.Attributes() {
		switch attr.Key {
		case "peer.service", "http.request.method", "http.response.status_code":
		default:
			t.Fatalf("unexpected downstream attribute %s", attr.Key)
		}
	}
}
