package s3

import (
	"net/http"
	"testing"
)

func TestParseBucketStats_Success(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderObjectCount, "42466")
	h.Set(HeaderBytesUsed, "753402247971")

	stats, err := ParseBucketStats(h)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.ObjectCount != 42466 {
		t.Errorf("ObjectCount = %d, want 42466", stats.ObjectCount)
	}
	if stats.BytesUsed != 753402247971 {
		t.Errorf("BytesUsed = %d, want 753402247971", stats.BytesUsed)
	}
}

func TestParseBucketStats_Whitespace(t *testing.T) {
	h := http.Header{}
	h.Set(HeaderObjectCount, "  100 ")
	h.Set(HeaderBytesUsed, "2048")

	stats, err := ParseBucketStats(h)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.ObjectCount != 100 || stats.BytesUsed != 2048 {
		t.Errorf("got %+v, want {100 2048}", stats)
	}
}

func TestParseBucketStats_MissingHeaders(t *testing.T) {
	tests := map[string]http.Header{
		"both missing":         {},
		"object count missing": {HeaderBytesUsed: []string{"1"}},
		"bytes used missing":   {HeaderObjectCount: []string{"1"}},
	}
	for name, h := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseBucketStats(h); err == nil {
				t.Fatalf("expected error for %q, got nil", name)
			}
		})
	}
}

func TestParseBucketStats_InvalidValues(t *testing.T) {
	tests := map[string]http.Header{
		"non-numeric object count": {
			HeaderObjectCount: []string{"abc"},
			HeaderBytesUsed:   []string{"10"},
		},
		"non-numeric bytes used": {
			HeaderObjectCount: []string{"10"},
			HeaderBytesUsed:   []string{"12.5"},
		},
		"negative object count": {
			HeaderObjectCount: []string{"-1"},
			HeaderBytesUsed:   []string{"10"},
		},
		"empty value": {
			HeaderObjectCount: []string{""},
			HeaderBytesUsed:   []string{"10"},
		},
	}
	for name, h := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseBucketStats(h); err == nil {
				t.Fatalf("expected error for %q, got nil", name)
			}
		})
	}
}
