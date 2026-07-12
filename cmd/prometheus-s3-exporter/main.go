package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/makerspace-darmstadt/prometheus-s3-exporter/internal/config"
	"github.com/makerspace-darmstadt/prometheus-s3-exporter/internal/exporter"
	"github.com/makerspace-darmstadt/prometheus-s3-exporter/internal/s3"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error", "error", err)
		os.Exit(1)
	}

	client, err := s3.New(cfg.Endpoint, cfg.AccessKey, cfg.SecretKey, cfg.Region, nil)
	if err != nil {
		logger.Error("failed to create S3 client", "error", err)
		os.Exit(1)
	}

	// /metrics carries only the exporter's own runtime metrics. Bucket scraping
	// is driven by Prometheus through the /probe?target=<bucket> endpoint.
	registry := prometheus.NewRegistry()
	registry.MustRegister(prometheus.NewGoCollector())
	registry.MustRegister(prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		ErrorHandling: promhttp.ContinueOnError,
	}))
	mux.Handle("/probe", exporter.ProbeHandler(client, cfg.Timeout, logger))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html>
<html><head><title>Prometheus S3 Exporter</title></head>
<body><h1>Prometheus S3 Exporter</h1>
<ul>
<li><a href="/metrics">/metrics</a> — exporter runtime metrics</li>
<li><code>/probe?target=&lt;bucket&gt;</code> — scrape a bucket (driven by Prometheus)</li>
</ul></body></html>`))
	})

	logger.Info("starting prometheus-s3-exporter",
		"version", version,
		"listen", cfg.ListenAddr,
		"endpoint", cfg.Endpoint,
		"region", cfg.Region,
	)

	server := &http.Server{Addr: cfg.ListenAddr, Handler: mux}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("http server failed", "error", err)
		os.Exit(1)
	}
}
