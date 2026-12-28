package storage

import (
	"strings"
	"testing"
	"time"
)

func TestPresignPutURL(t *testing.T) {
	s := &S3Signer{
		PublicEndpoint: "http://127.0.0.1:8333",
		Region:         "us-east-1",
		Bucket:         "prelude-private",
		AccessKey:      "key",
		SecretKey:      "secret",
	}
	u, err := s.PresignPutURL("avatars/1/pic.png", 5*time.Minute, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("PresignPutURL: %v", err)
	}
	for _, want := range []string{
		"http://127.0.0.1:8333/prelude-private/avatars/1/pic.png?",
		"X-Amz-Algorithm=AWS4-HMAC-SHA256",
		"X-Amz-Expires=300",
		"X-Amz-Signature=",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("presigned URL missing %q: %s", want, u)
		}
	}
}

func TestNegotiateFormat(t *testing.T) {
	if NegotiateFormat("image/avif,image/webp,*/*") != AVIF {
		t.Fatal("expected AVIF")
	}
	if NegotiateFormat("image/webp,*/*") != WebP {
		t.Fatal("expected WebP")
	}
	if NegotiateFormat("*/*") != JPEG {
		t.Fatal("expected JPEG")
	}
}
