package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/d0ugal/promexporter/config"
	"github.com/d0ugal/promexporter/metrics"
)

func TestRequestLogging(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		level  slog.Level
		logged bool
	}{
		{"scrape", "/metrics", slog.LevelInfo, false},
		{"probe", "/health", slog.LevelInfo, false},
		{"scrape when debugging", "/metrics", slog.LevelDebug, true},
		{"web page", "/", slog.LevelInfo, true},
		{"not found", "/nope", slog.LevelInfo, true},
	}

	srv := New(&minimalConfig{server: &config.ServerConfig{}}, metrics.NewRegistry("logging_test_info"), "test", nil, nil)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer

			previous := slog.Default()
			defer slog.SetDefault(previous)

			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: tt.level})))
			srv.router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.path, nil))

			if got := bytes.Contains(logs.Bytes(), []byte("HTTP request")); got != tt.logged {
				t.Errorf("logged = %v, want %v: %s", got, tt.logged, logs.String())
			}
		})
	}
}
