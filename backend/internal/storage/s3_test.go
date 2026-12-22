package storage

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/config"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
)

// recorder answers every request with an empty success, and keeps the requests
type recorder struct {
	mu       sync.Mutex
	requests []*http.Request
}

func (r *recorder) Do(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		io.Copy(io.Discard, req.Body)
	}
	r.mu.Lock()
	r.requests = append(r.requests, req)
	r.mu.Unlock()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Length": {"0"}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}, nil
}

// Backblaze B2 rejects the checksum headers that the AWS SDK sends by default
func TestNoDefaultChecksums(t *testing.T) {
	t.Setenv("AWS_ENDPOINT_URL_S3", "https://s3.us-west-004.backblazeb2.com")
	config.AppConfig = &config.Config{
		AWSRegion:          "us-west-004",
		AWSAccessKeyID:     "key",
		AWSSecretAccessKey: "secret",
		AWSS3Bucket:        "bucket",
	}
	rec := &recorder{}
	s, err := newS3Storage(awsconfig.WithHTTPClient(rec))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := s.Upload(ctx, strings.NewReader("data"), "png", "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := s.UploadFile(ctx, "s3_test.go", "converted/a.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.Download(ctx, "uploads/a.png", t.TempDir()+"/a.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "uploads/a.png"); err != nil {
		t.Fatal(err)
	}
	if len(rec.requests) != 4 {
		t.Fatalf("got %d requests, want 4", len(rec.requests))
	}
	for _, req := range rec.requests {
		for name := range req.Header {
			if strings.HasPrefix(strings.ToLower(name), "x-amz-checksum") || strings.EqualFold(name, "x-amz-sdk-checksum-algorithm") {
				t.Errorf("%s %s sent header %s", req.Method, req.URL.Path, name)
			}
		}
		if strings.Contains(req.Header.Get("Content-Encoding"), "aws-chunked") {
			t.Errorf("%s %s used a chunked upload with a trailing checksum", req.Method, req.URL.Path)
		}
	}

	link, err := s.GeneratePresignedURL(ctx, "converted/a.png", "my file.png", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("response-content-disposition"); got != "attachment; filename*=UTF-8''my%20file.png" {
		t.Errorf("download name = %q", got)
	}
	for name := range u.Query() {
		if strings.HasPrefix(strings.ToLower(name), "x-amz-checksum") {
			t.Errorf("download link has %s", name)
		}
	}
}
