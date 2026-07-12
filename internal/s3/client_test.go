package s3

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHeadBucket_IssuesSignedHeadRequest(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotSha, gotDate string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotSha = r.Header.Get("X-Amz-Content-Sha256")
		gotDate = r.Header.Get("X-Amz-Date")

		w.Header().Set(HeaderObjectCount, "42466")
		w.Header().Set(HeaderBytesUsed, "753402247971")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := New(srv.URL, "AKIDEXAMPLE", "SECRETKEY", "fsn1", srv.Client())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	hdr, err := client.HeadBucket(context.Background(), "example")
	if err != nil {
		t.Fatalf("HeadBucket: %v", err)
	}

	if gotMethod != http.MethodHead {
		t.Errorf("method = %q, want HEAD (exporter must never list objects)", gotMethod)
	}
	if gotPath != "/example" {
		t.Errorf("path = %q, want /example", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/") {
		t.Errorf("Authorization header not SigV4: %q", gotAuth)
	}
	if !strings.Contains(gotAuth, "SignedHeaders=host;x-amz-content-sha256;x-amz-date") {
		t.Errorf("Authorization missing expected SignedHeaders: %q", gotAuth)
	}
	if gotSha != emptyPayloadHash {
		t.Errorf("X-Amz-Content-Sha256 = %q, want empty-payload hash", gotSha)
	}
	if gotDate == "" {
		t.Error("X-Amz-Date header not set")
	}

	stats, err := ParseBucketStats(hdr)
	if err != nil {
		t.Fatalf("ParseBucketStats: %v", err)
	}
	if stats.ObjectCount != 42466 || stats.BytesUsed != 753402247971 {
		t.Errorf("unexpected stats: %+v", stats)
	}
}

func TestHeadBucket_Non2xxReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden) // e.g. auth failure
	}))
	defer srv.Close()

	client, err := New(srv.URL, "k", "s", "fsn1", srv.Client())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := client.HeadBucket(context.Background(), "denied"); err == nil {
		t.Fatal("expected error for 403 response, got nil")
	}
}

func TestHeadBucket_NetworkFailureReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // server is now unreachable

	client, err := New(url, "k", "s", "fsn1", &http.Client{Timeout: time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := client.HeadBucket(context.Background(), "any"); err == nil {
		t.Fatal("expected network error, got nil")
	}
}

func TestNew_RejectsRelativeEndpoint(t *testing.T) {
	if _, err := New("not-a-url", "k", "s", "fsn1", nil); err == nil {
		t.Fatal("expected error for endpoint without scheme/host")
	}
}
