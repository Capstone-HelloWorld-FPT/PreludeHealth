package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// A guideline's PDF can take minutes on a slow connection; the caller's context may end it earlier.
var objectClient = &http.Client{Timeout: 5 * time.Minute}

// Put stores an object, replacing one with the same key.
func (s *S3Signer) Put(ctx context.Context, objectKey, contentType string, body io.Reader, size int64) error {
	resp, err := s.request(ctx, http.MethodPut, objectKey, contentType, body, size)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Open returns an object's content, which the caller closes, and its size.
func (s *S3Signer) Open(ctx context.Context, objectKey string) (io.ReadCloser, int64, error) {
	resp, err := s.request(ctx, http.MethodGet, objectKey, "", nil, 0)
	if err != nil {
		return nil, 0, err
	}
	return resp.Body, resp.ContentLength, nil
}

// Delete removes an object. Removing one that isn't there succeeds.
func (s *S3Signer) Delete(ctx context.Context, objectKey string) error {
	resp, err := s.request(ctx, http.MethodDelete, objectKey, "", nil, 0)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (s *S3Signer) request(ctx context.Context, method, objectKey, contentType string, body io.Reader, size int64) (*http.Response, error) {
	signedURL, err := s.presign(method, s.Endpoint, objectKey, 5*time.Minute, time.Now())
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, signedURL, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.ContentLength = size
	resp, err := objectClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("storage: %s %s failed", method, objectKey) // The error itself holds the signed URL.
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("storage: %s %s returned status %d", method, objectKey, resp.StatusCode)
	}
	return resp, nil
}
