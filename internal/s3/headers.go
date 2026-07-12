package s3

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// RGW response headers exposed by Ceph RadosGW (used by Hetzner Object Storage)
// on a HEAD Bucket request.
const (
	HeaderObjectCount = "x-rgw-object-count"
	HeaderBytesUsed   = "x-rgw-bytes-used"
)

// BucketStats holds the values parsed from the RGW HEAD Bucket response headers.
type BucketStats struct {
	ObjectCount int64
	BytesUsed   int64
}

// ParseBucketStats extracts the object count and used bytes from the RGW headers.
//
// It returns an error when a required header is missing, when a value cannot be
// parsed as a non-negative integer, so callers can mark the scrape as failed.
func ParseBucketStats(h http.Header) (BucketStats, error) {
	var stats BucketStats

	objects, err := parseHeaderInt(h, HeaderObjectCount)
	if err != nil {
		return BucketStats{}, err
	}
	bytesUsed, err := parseHeaderInt(h, HeaderBytesUsed)
	if err != nil {
		return BucketStats{}, err
	}

	stats.ObjectCount = objects
	stats.BytesUsed = bytesUsed
	return stats, nil
}

func parseHeaderInt(h http.Header, name string) (int64, error) {
	raw := h.Get(name)
	if raw == "" {
		return 0, fmt.Errorf("missing required header %q", name)
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q for header %q: %w", raw, name, err)
	}
	if v < 0 {
		return 0, fmt.Errorf("negative value %d for header %q", v, name)
	}
	return v, nil
}
