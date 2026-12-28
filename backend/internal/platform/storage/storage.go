// Package storage provides pure-Go AWS SigV4 presigned S3 PUT URLs and private Imgproxy fetching.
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
	"net/url"
	"strings"
	"time"
)

type S3Signer struct {
	// Endpoint is where this server reaches the bucket; browsers use PublicEndpoint.
	Endpoint       string
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
}

// PresignPutURL builds an AWS Signature Version 4 path-style presigned PUT URL (for SeaweedFS/S3).
func (s *S3Signer) PresignPutURL(objectKey string, expires time.Duration, now time.Time) (string, error) {
	return s.presign(http.MethodPut, s.PublicEndpoint, objectKey, expires, now)
}

func (s *S3Signer) presign(method, endpoint, objectKey string, expires time.Duration, now time.Time) (string, error) {
	u, err := url.Parse(strings.TrimRight(endpoint, "/"))
	if err != nil {
		return "", fmt.Errorf("storage: parse endpoint: %w", err)
	}
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.Region)

	canonicalURI := "/" + s.Bucket + "/" + strings.TrimLeft(objectKey, "/")
	q := url.Values{}
	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", s.AccessKey+"/"+credentialScope)
	q.Set("X-Amz-Date", amzDate)
	q.Set("X-Amz-Expires", fmt.Sprintf("%d", int(expires.Seconds())))
	q.Set("X-Amz-SignedHeaders", "host")
	canonicalQuery := q.Encode()

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		canonicalQuery,
		"host:" + u.Host + "\n",
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	sum := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		hex.EncodeToString(sum[:]),
	}, "\n")

	sigKey := deriveSigningKey(s.SecretKey, dateStamp, s.Region, "s3")
	sig := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))

	return fmt.Sprintf("%s://%s%s?%s&X-Amz-Signature=%s", u.Scheme, u.Host, canonicalURI, canonicalQuery, sig), nil
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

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
		client = &http.Client{Timeout: 10 * time.Second}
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
