package exporter

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/makerspace-darmstadt/prometheus-s3-exporter/internal/s3"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// fakeClient implements HeadBucketClient with canned responses per bucket.
type fakeClient struct {
	responses map[string]http.Header
	errs      map[string]error
}

func (f *fakeClient) HeadBucket(_ context.Context, bucket string) (http.Header, error) {
	if err, ok := f.errs[bucket]; ok {
		return nil, err
	}
	if h, ok := f.responses[bucket]; ok {
		return h, nil
	}
	return nil, errors.New("no canned response")
}

func header(objects, bytes string) http.Header {
	h := http.Header{}
	h.Set(s3.HeaderObjectCount, objects)
	h.Set(s3.HeaderBytesUsed, bytes)
	return h
}

func TestCollector_SuccessfulMetricGeneration(t *testing.T) {
	client := &fakeClient{responses: map[string]http.Header{
		"example": header("42466", "753402247971"),
	}}
	c := newBucketCollector(client, "example", time.Second, nil)

	const want = `
# HELP s3_bucket_objects_total Number of objects stored in the bucket (from x-rgw-object-count).
# TYPE s3_bucket_objects_total gauge
s3_bucket_objects_total{bucket="example"} 42466
# HELP s3_bucket_size_bytes Bytes used by the bucket (from x-rgw-bytes-used).
# TYPE s3_bucket_size_bytes gauge
s3_bucket_size_bytes{bucket="example"} 7.53402247971e+11
# HELP s3_bucket_scrape_success Whether the scrape of the bucket succeeded (1) or failed (0).
# TYPE s3_bucket_scrape_success gauge
s3_bucket_scrape_success{bucket="example"} 1
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want),
		"s3_bucket_objects_total", "s3_bucket_size_bytes", "s3_bucket_scrape_success"); err != nil {
		t.Fatal(err)
	}
}

func TestCollector_FailureSetsScrapeSuccessZero(t *testing.T) {
	client := &fakeClient{errs: map[string]error{"broken": errors.New("boom")}}
	c := newBucketCollector(client, "broken", time.Second, nil)

	const want = `
# HELP s3_bucket_scrape_success Whether the scrape of the bucket succeeded (1) or failed (0).
# TYPE s3_bucket_scrape_success gauge
s3_bucket_scrape_success{bucket="broken"} 0
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "s3_bucket_scrape_success"); err != nil {
		t.Fatal(err)
	}
	// No objects/size series on failure.
	if n := testutil.CollectAndCount(c, "s3_bucket_objects_total"); n != 0 {
		t.Errorf("expected no objects metric on failure, got %d", n)
	}
}

func TestCollector_MissingHeadersMarksFailure(t *testing.T) {
	client := &fakeClient{responses: map[string]http.Header{
		"nohdr": {}, // 2xx but without RGW headers
	}}
	c := newBucketCollector(client, "nohdr", time.Second, nil)

	const want = `
# HELP s3_bucket_scrape_success Whether the scrape of the bucket succeeded (1) or failed (0).
# TYPE s3_bucket_scrape_success gauge
s3_bucket_scrape_success{bucket="nohdr"} 0
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "s3_bucket_scrape_success"); err != nil {
		t.Fatal(err)
	}
}
