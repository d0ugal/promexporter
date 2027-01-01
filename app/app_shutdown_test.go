package app

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/d0ugal/promexporter/config"
	"github.com/d0ugal/promexporter/metrics"
	"github.com/prometheus/client_golang/prometheus"
)

// slowCollector makes a scrape take long enough to be interrupted.
type slowCollector struct {
	desc    *prometheus.Desc
	started chan struct{}
	delay   time.Duration
}

func (c *slowCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc }

func (c *slowCollector) Collect(ch chan<- prometheus.Metric) {
	close(c.started)
	time.Sleep(c.delay)

	ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, 1)
}

// Run must not return, and so end the process, while a scrape is in progress.
func TestRun_WaitsForScrapeInProgress(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	registry := metrics.NewRegistry("shutdown_test_info")
	slow := &slowCollector{
		desc:    prometheus.NewDesc("slow_metric", "help", nil, nil),
		started: make(chan struct{}),
		delay:   time.Second,
	}
	registry.GetRegistry().MustRegister(slow)

	a := New("test-exporter").
		WithConfig(&mockConfig{
			logging: &config.LoggingConfig{Level: "error", Format: "json"},
			server:  &config.ServerConfig{Host: "127.0.0.1", Port: port},
		}).
		WithMetrics(registry).
		Build()

	runReturned := make(chan error, 1)

	go func() { runReturned <- a.Run() }()

	scraped := make(chan error, 1)

	go func() {
		var resp *http.Response

		for range 50 {
			if resp, err = http.Get(fmt.Sprintf("http://127.0.0.1:%d/metrics", port)); err == nil {
				break
			}

			time.Sleep(20 * time.Millisecond)
		}

		if err != nil {
			scraped <- err

			return
		}

		_, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		scraped <- err
	}()

	<-slow.started

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-runReturned:
		t.Fatalf("Run returned while a scrape was in progress: %v", err)
	case err := <-scraped:
		if err != nil {
			t.Fatalf("scrape failed: %v", err)
		}
	}

	select {
	case err := <-runReturned:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}
