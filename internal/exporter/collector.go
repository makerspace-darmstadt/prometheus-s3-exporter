// Package exporter turns a single bucket's HEAD Bucket response into Prometheus
// metrics and exposes them through a blackbox-exporter-style probe handler.
package exporter

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/makerspace-darmstadt/prometheus-s3-exporter/internal/s3"

	"github.com/prometheus/client_golang/prometheus"
)

// HeadBucketClient is the subset of s3.Client the collector needs; it lets the
// collector be unit-tested with a fake.
type HeadBucketClient interface {
	HeadBucket(ctx context.Context, bucket string) (http.Header, error)
}

var (
	objectsDesc = prometheus.NewDesc("s3_bucket_objects_total",
		"Number of objects stored in the bucket (from x-rgw-object-count).",
		[]string{"bucket"}, nil)
	sizeDesc = prometheus.NewDesc("s3_bucket_size_bytes",
		"Bytes used by the bucket (from x-rgw-bytes-used).",
		[]string{"bucket"}, nil)
	successDesc = prometheus.NewDesc("s3_bucket_scrape_success",
		"Whether the scrape of the bucket succeeded (1) or failed (0).",
		[]string{"bucket"}, nil)
	durationDesc = prometheus.NewDesc("s3_bucket_scrape_duration_seconds",
		"Duration of the HEAD Bucket request in seconds.",
		[]string{"bucket"}, nil)
)

// bucketCollector scrapes a single bucket with one HEAD request per collect.
type bucketCollector struct {
	client  HeadBucketClient
	bucket  string
	timeout time.Duration
	logger  *slog.Logger
}

func newBucketCollector(client HeadBucketClient, bucket string, timeout time.Duration, logger *slog.Logger) *bucketCollector {
	if logger == nil {
		logger = slog.Default()
	}
	return &bucketCollector{client: client, bucket: bucket, timeout: timeout, logger: logger}
}

// Describe implements prometheus.Collector.
func (c *bucketCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- objectsDesc
	ch <- sizeDesc
	ch <- successDesc
	ch <- durationDesc
}

// Collect implements prometheus.Collector.
func (c *bucketCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	start := time.Now()
	header, err := c.client.HeadBucket(ctx, c.bucket)
	elapsed := time.Since(start).Seconds()

	success := 1.0
	if err != nil {
		success = 0
		c.logger.Error("bucket scrape failed", "bucket", c.bucket, "error", err)
	} else if stats, perr := s3.ParseBucketStats(header); perr != nil {
		success = 0
		c.logger.Error("failed to parse RGW headers", "bucket", c.bucket, "error", perr)
	} else {
		ch <- prometheus.MustNewConstMetric(objectsDesc, prometheus.GaugeValue, float64(stats.ObjectCount), c.bucket)
		ch <- prometheus.MustNewConstMetric(sizeDesc, prometheus.GaugeValue, float64(stats.BytesUsed), c.bucket)
	}

	// Diagnostic metrics are always emitted, success or failure.
	ch <- prometheus.MustNewConstMetric(durationDesc, prometheus.GaugeValue, elapsed, c.bucket)
	ch <- prometheus.MustNewConstMetric(successDesc, prometheus.GaugeValue, success, c.bucket)
}
