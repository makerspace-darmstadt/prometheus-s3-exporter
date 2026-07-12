package exporter

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// ProbeHandler implements the blackbox-exporter-style multi-target pattern.
//
// Prometheus passes the bucket to scrape via the "target" query parameter,
// typically populated from __param_target through relabeling. Each request
// scrapes exactly one bucket, so the exporter keeps no per-target state.
func ProbeHandler(client HeadBucketClient, timeout time.Duration, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bucket := r.URL.Query().Get("target")
		if bucket == "" {
			http.Error(w, "missing required query parameter: 'target'", http.StatusBadRequest)
			return
		}

		reg := prometheus.NewRegistry()
		reg.MustRegister(newBucketCollector(client, bucket, timeout, logger))
		promhttp.HandlerFor(reg, promhttp.HandlerOpts{
			ErrorHandling: promhttp.ContinueOnError,
		}).ServeHTTP(w, r)
	}
}
