// Package s3 issues AWS Signature Version 4 signed requests against an
// S3-compatible endpoint. It deliberately only supports HEAD Bucket: this
// exporter never lists objects.
package s3

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// emptyPayloadHash is the SHA-256 of an empty body, used for HEAD requests.
const emptyPayloadHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// Client issues AWS Signature Version 4 signed requests against an
// S3-compatible endpoint. It deliberately only supports HEAD Bucket: this
// exporter never lists objects.
type Client struct {
	endpoint   *url.URL
	accessKey  string
	secretKey  string
	region     string
	service    string
	httpClient *http.Client

	// now is overridable in tests; defaults to time.Now.
	now func() time.Time
}

// New builds a client for the given endpoint. The endpoint must be an
// absolute URL such as "https://fsn1.your-objectstorage.com". Requests are
// path-style (endpoint/bucket), which every Ceph RGW deployment supports.
func New(endpoint, accessKey, secretKey, region string, httpClient *http.Client) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid S3 endpoint %q: %w", endpoint, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("S3 endpoint %q must be an absolute URL (scheme://host)", endpoint)
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{
		endpoint:   u,
		accessKey:  accessKey,
		secretKey:  secretKey,
		region:     region,
		service:    "s3",
		httpClient: httpClient,
		now:        time.Now,
	}, nil
}

// HeadBucket performs a single signed HEAD Bucket request and returns the
// response headers. It returns an error for any non-2xx status, so callers can
// distinguish authentication failures, missing buckets and network errors.
func (c *Client) HeadBucket(ctx context.Context, bucket string) (http.Header, error) {
	u := *c.endpoint
	// Path-style addressing: <endpoint>/<bucket>
	u.Path = singleJoiningSlash(c.endpoint.Path, bucket)

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("building request for bucket %q: %w", bucket, err)
	}

	c.sign(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HEAD bucket %q: %w", bucket, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HEAD bucket %q returned unexpected status %d (%s)",
			bucket, resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	return resp.Header, nil
}

// sign adds the SigV4 Authorization and required amz headers to req.
func (c *Client) sign(req *http.Request) {
	t := c.now().UTC()
	amzDate := t.Format("20060102T150405Z")
	dateStamp := t.Format("20060102")

	// Host comes from the URL; setting req.Host keeps net/http and the
	// signature in agreement even behind proxies.
	host := req.URL.Host
	req.Host = host

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", emptyPayloadHash)

	canonicalURI := canonicalURIEncode(req.URL.Path)
	canonicalQuery := "" // HEAD Bucket carries no query parameters
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := strings.Join([]string{
		"host:" + host,
		"x-amz-content-sha256:" + emptyPayloadHash,
		"x-amz-date:" + amzDate,
	}, "\n") + "\n"

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		emptyPayloadHash,
	}, "\n")

	scope := strings.Join([]string{dateStamp, c.region, c.service, "aws4_request"}, "/")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hexSHA256([]byte(canonicalRequest)),
	}, "\n")

	signingKey := c.signingKey(dateStamp)
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	authorization := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.accessKey, scope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authorization)
}

func (c *Client) signingKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+c.secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(c.region))
	kService := hmacSHA256(kRegion, []byte(c.service))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func hexSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// canonicalURIEncode URI-encodes each path segment per the SigV4 spec while
// preserving the '/' separators. An empty path canonicalises to "/".
func canonicalURIEncode(p string) string {
	if p == "" {
		return "/"
	}
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = uriEncode(s)
	}
	return strings.Join(segments, "/")
}

// uriEncode encodes a string per RFC 3986, leaving the AWS-unreserved set
// (A-Z a-z 0-9 - _ . ~) untouched.
func uriEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

func singleJoiningSlash(a, b string) string {
	a = strings.TrimSuffix(a, "/")
	b = strings.TrimPrefix(b, "/")
	if a == "" {
		return "/" + b
	}
	return a + "/" + b
}
