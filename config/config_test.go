package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoad_CollectionInterval(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want time.Duration
		set  bool
	}{
		{"set", "metrics:\n  collection:\n    default_interval: 5m\n", 5 * time.Minute, true},
		{"section without interval", "metrics:\n  collection: {}\n", 30 * time.Second, false},
		{"null interval", "metrics:\n  collection:\n    default_interval:\n", 30 * time.Second, false},
		{"no section", "server:\n  port: 9000\n", 30 * time.Second, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}

			cfg, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			got := cfg.Metrics.Collection
			if got.DefaultInterval.Duration != tt.want || got.DefaultIntervalSet != tt.set {
				t.Errorf("interval = %v (set %v), want %v (set %v)", got.DefaultInterval, got.DefaultIntervalSet, tt.want, tt.set)
			}
		})
	}
}
