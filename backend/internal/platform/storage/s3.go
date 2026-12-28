// Package storage provides S3 object operations/presigning (via AWS SDK v2) and private Imgproxy fetching.
package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// A guideline's PDF can take minutes on a slow connection; the caller's context may end it earlier.
var objectClient = &http.Client{Timeout: 5 * time.Minute}

// S3 talks to an S3-compatible bucket (SeaweedFS/S3) using AWS SDK v2.
type S3 struct {
	// Endpoint is where this server reaches the bucket; browsers use PublicEndpoint.
	Endpoint       string
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
}

func (s *S3) client(endpoint string) *s3.Client {
	region := s.Region
	if region == "" {
		region = "us-east-1"
	}
	var creds aws.CredentialsProvider = aws.AnonymousCredentials{}
	if s.AccessKey != "" || s.SecretKey != "" {
		creds = credentials.NewStaticCredentialsProvider(s.AccessKey, s.SecretKey, "")
	}
	cfg := aws.Config{
		Region:                     region,
		Credentials:                creds,
		HTTPClient:                 objectClient,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(strings.TrimRight(endpoint, "/"))
		o.UsePathStyle = true
	})
}

// PresignPutURL builds an AWS Signature Version 4 path-style presigned PUT URL (for SeaweedFS/S3).
func (s *S3) PresignPutURL(ctx context.Context, objectKey string, expires time.Duration) (string, error) {
	presigner := s3.NewPresignClient(s.client(s.PublicEndpoint))
	req, err := presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(strings.TrimLeft(objectKey, "/")),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		return "", fmt.Errorf("storage: presign put %s: %w", objectKey, err)
	}
	return req.URL, nil
}

// Put stores an object, replacing one with the same key.
func (s *S3) Put(ctx context.Context, objectKey, contentType string, body io.Reader, size int64) error {
	_, err := s.client(s.Endpoint).PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.Bucket),
		Key:           aws.String(strings.TrimLeft(objectKey, "/")),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
		Body:          body,
	})
	if err != nil {
		return fmt.Errorf("storage: PUT %s failed: %w", objectKey, err)
	}
	return nil
}

// Open returns an object's content, which the caller closes, and its size.
func (s *S3) Open(ctx context.Context, objectKey string) (io.ReadCloser, int64, error) {
	out, err := s.client(s.Endpoint).GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(strings.TrimLeft(objectKey, "/")),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("storage: GET %s failed: %w", objectKey, err)
	}
	var size int64 = -1
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	return out.Body, size, nil
}

// Delete removes an object. Removing one that isn't there succeeds.
func (s *S3) Delete(ctx context.Context, objectKey string) error {
	_, err := s.client(s.Endpoint).DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(strings.TrimLeft(objectKey, "/")),
	})
	if err != nil {
		return fmt.Errorf("storage: DELETE %s failed: %w", objectKey, err)
	}
	return nil
}
