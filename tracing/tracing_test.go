package tracing

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/d0ugal/promexporter/config"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func enabledConfig(endpoint string) *config.TracingConfig {
	enabled := true

	return &config.TracingConfig{Enabled: &enabled, ServiceName: "svc", Endpoint: endpoint}
}

// The headers carry the collector's credentials, so debug logs must not.
func TestNewTracer_DoesNotLogHeaderValues(t *testing.T) {
	var logs bytes.Buffer

	previous := slog.Default()
	defer slog.SetDefault(previous)

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))

	cfg := &config.TracingConfig{Headers: map[string]string{"Authorization": "Basic c2VjcmV0"}}
	if _, err := NewTracer(cfg); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(logs.String(), "c2VjcmV0") {
		t.Errorf("header value was logged: %s", logs.String())
	}

	if !strings.Contains(logs.String(), "Authorization") {
		t.Errorf("header name missing from logs: %s", logs.String())
	}
}

func TestNewTracer_RejectsEndpointWithoutSchemeOrHost(t *testing.T) {
	for _, endpoint := range []string{"localhost:4318", "tempo", "http://", "grpc://tempo:4317"} {
		if _, err := NewTracer(enabledConfig(endpoint)); err == nil {
			t.Errorf("endpoint %q was accepted", endpoint)
		}
	}
}

func TestRecordError_MarksSpanAsFailed(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	tracer := &Tracer{tracer: provider.Tracer("test"), config: enabledConfig("http://unused")}

	span := tracer.NewCollectorSpan(context.Background(), "collector", "collect")
	span.RecordError(errors.New("boom"))
	span.End()

	ctx, plain := tracer.StartSpan(context.Background(), "plain")
	RecordSpanError(ctx, errors.New("boom"))
	plain.End()

	ended := recorder.Ended()
	if len(ended) != 2 {
		t.Fatalf("spans = %d, want 2", len(ended))
	}

	for _, got := range ended {
		if got.Status().Code != codes.Error || got.Status().Description != "boom" {
			t.Errorf("%s status = %+v, want Error: boom", got.Name(), got.Status())
		}
	}
}

// Spans must carry the exporter's own version, not a fixed "1.0.0".
func TestNewTracerWithVersion_ExportsServiceVersion(t *testing.T) {
	received := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- body
	}))

	defer server.Close()

	tracer, err := NewTracerWithVersion(enabledConfig(server.URL+"/v1/traces"), "v9.8.7")
	if err != nil {
		t.Fatal(err)
	}

	tracer.NewCollectorSpan(context.Background(), "collector", "collect").End()

	if err := tracer.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	select {
	case body := <-received:
		if !bytes.Contains(body, []byte("v9.8.7")) {
			t.Error("service version missing from exported span")
		}

		if bytes.Contains(body, []byte("1.0.0")) {
			t.Error("exported span claims version 1.0.0")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no span was exported")
	}
}

// A collector can create tens of thousands of spans an hour, so they must not
// each add lines to the debug log as well.
func TestCollectorSpan_DoesNotLog(t *testing.T) {
	var logs bytes.Buffer

	previous := slog.Default()
	defer slog.SetDefault(previous)

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))

	provider := sdktrace.NewTracerProvider()
	enabled := &Tracer{tracer: provider.Tracer("test"), config: enabledConfig("http://unused")}

	for _, tracer := range []*Tracer{enabled, {}} {
		span := tracer.NewCollectorSpan(context.Background(), "collector", "collect")
		span.AddEvent("event")
		span.End()
	}

	if logs.Len() > 0 {
		t.Errorf("spans were logged:\n%s", logs.String())
	}
}
