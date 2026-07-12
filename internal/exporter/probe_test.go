package exporter

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProbeHandler_Target(t *testing.T) {
	client := &fakeClient{responses: map[string]http.Header{
		"example": header("42466", "753402247971"),
	}}
	h := ProbeHandler(client, time.Second, nil)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/probe?target=example", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := rr.Body.String()
	// Object count and success render as stable integers; the size value's exact
	// float formatting is covered by TestCollector_* (via testutil), so here we
	// only assert the size series is present.
	for _, want := range []string{
		`s3_bucket_objects_total{bucket="example"} 42466`,
		`s3_bucket_scrape_success{bucket="example"} 1`,
		`s3_bucket_size_bytes{bucket="example"} `,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("probe output missing %q\n---\n%s", want, body)
		}
	}
}

func TestProbeHandler_MissingTarget(t *testing.T) {
	h := ProbeHandler(&fakeClient{}, time.Second, nil)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/probe", nil))

	if rr.Code != http.StatusBadRequest {
		body, _ := io.ReadAll(rr.Body)
		t.Fatalf("status = %d, want 400 (body: %s)", rr.Code, body)
	}
}
