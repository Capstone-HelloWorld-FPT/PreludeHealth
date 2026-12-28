package ratelimit

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	lim := New()
	if !lim.Allow("key", 2, time.Minute) || !lim.Allow("key", 2, time.Minute) {
		t.Fatal("first 2 requests should be allowed")
	}
	if lim.Allow("key", 2, time.Minute) {
		t.Fatal("3rd request should be throttled")
	}
}
