package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var defaultHTTPClient = &http.Client{Timeout: 10 * time.Second}

type Format struct {
	Extension   string
	ContentType string
}

var (
	AVIF = Format{"avif", "image/avif"}
	WebP = Format{"webp", "image/webp"}
	JPEG = Format{"jpg", "image/jpeg"}
)

func NegotiateFormat(accept string) Format {
	switch {
	case strings.Contains(accept, AVIF.ContentType):
		return AVIF
	case strings.Contains(accept, WebP.ContentType):
		return WebP
	default:
		return JPEG
	}
}

type Imgproxy struct {
	URL    string
	Key    string
	Salt   string
	Bucket string
	HTTP   *http.Client
}

// Square fetches a square-cropped private image via signed imgproxy URL.
func (c *Imgproxy) Square(ctx context.Context, objectKey string, size int, format Format) ([]byte, error) {
	path := fmt.Sprintf("/rs:fill:%d:%d/q:80/plain/s3://%s/%s@%s", size, size, c.Bucket, strings.TrimLeft(objectKey, "/"), format.Extension)
	sig, err := c.sign(path)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.URL, "/")+"/"+sig+path, nil)
	if err != nil {
		return nil, err
	}
	client := c.HTTP
	if client == nil {
		client = defaultHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("storage: imgproxy returned status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (c *Imgproxy) sign(path string) (string, error) {
	key, err := hex.DecodeString(c.Key)
	if err != nil {
		return "", fmt.Errorf("storage: decode imgproxy key: %w", err)
	}
	salt, err := hex.DecodeString(c.Salt)
	if err != nil {
		return "", fmt.Errorf("storage: decode imgproxy salt: %w", err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(salt)
	mac.Write([]byte(path))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
