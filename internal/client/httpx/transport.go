package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	maxConcurrentRequests = 16
	maxConcurrentProbes   = 2
	retryDelay            = 50 * time.Millisecond
)

type dependencyTransport struct {
	name   string
	base   http.RoundTripper
	slots  chan struct{}
	probes chan struct{}
	tracer trace.Tracer
}

func newDependencyTransport(name string, base http.RoundTripper, limit int) *dependencyTransport {
	return &dependencyTransport{
		name:   name,
		base:   base,
		slots:  make(chan struct{}, limit),
		probes: make(chan struct{}, maxConcurrentProbes),
		tracer: otel.Tracer("overmindv.api-gateway.downstream"),
	}
}

// NewHTTPClient выделяет каждому сервису собственный лимит незавершённых запросов.
func NewHTTPClient(name string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		Transport:     newDependencyTransport(name, http.DefaultTransport, maxConcurrentRequests),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type healthProbeKey struct{}

// WithHealthProbe резервирует отдельную ёмкость для запроса готовности.
func WithHealthProbe(ctx context.Context) context.Context {
	return context.WithValue(ctx, healthProbeKey{}, true)
}

func (t *dependencyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, span := t.tracer.Start(req.Context(), "call "+t.name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("peer.service", t.name), attribute.String("http.request.method", req.Method)))

	slots := t.slots
	if ctx.Value(healthProbeKey{}) == true {
		slots = t.probes
	}
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		span.SetStatus(codes.Error, "request canceled")
		span.End()

		return nil, ctx.Err()
	}
	request := req.Clone(ctx)
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(request.Header))

	resp, err := t.base.RoundTrip(request)
	if err == nil && retryableRead(request, resp) {
		_ = resp.Body.Close()
		timer := time.NewTimer(retryDelay)
		defer timer.Stop()
		select {
		case <-timer.C:
			span.AddEvent("retry")
			resp, err = t.base.RoundTrip(request)
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err != nil {
		<-slots
		span.SetStatus(codes.Error, "transport failure")
		span.End()

		return nil, fmt.Errorf("downstream transport: %w", err)
	}

	span.SetAttributes(attribute.Int("http.response.status_code", resp.StatusCode))
	if resp.StatusCode >= http.StatusInternalServerError {
		span.SetStatus(codes.Error, "downstream failure")
	}
	resp.Body = &dependencyBody{
		ReadCloser: resp.Body,
		span:       span,
		release:    func() { <-slots },
	}

	return resp, nil
}

func retryableRead(req *http.Request, resp *http.Response) bool {
	if (req.Method != http.MethodGet && req.Method != http.MethodHead) ||
		(req.Body != nil && req.Body != http.NoBody) || resp.Header.Get("Retry-After") != "" {
		return false
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

type dependencyBody struct {
	io.ReadCloser
	span    trace.Span
	release func()
	once    sync.Once
}

func (b *dependencyBody) Read(buffer []byte) (int, error) {
	n, err := b.ReadCloser.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		b.span.SetStatus(codes.Error, "response body read failed")
	}

	return n, err
}

func (b *dependencyBody) Close() error {
	defer b.once.Do(func() {
		b.span.End()
		b.release()
	})

	return b.ReadCloser.Close()
}
