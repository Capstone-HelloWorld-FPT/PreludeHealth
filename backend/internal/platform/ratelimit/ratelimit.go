// Package ratelimit limits how often something may happen, in memory.
package ratelimit

import (
	"maps"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
	window   time.Duration
}

// Limiter enforces per-key token-bucket rate limits using golang.org/x/time/rate.
type Limiter struct {
	mu        sync.Mutex
	entries   map[string]*limiterEntry
	nextSweep time.Time
}

func New() *Limiter {
	return &Limiter{entries: make(map[string]*limiterEntry)}
}

func (r *Limiter) Allow(key string, limit int, window time.Duration) bool {
	now := time.Now()
	r.mu.Lock()
	if now.After(r.nextSweep) {
		maps.DeleteFunc(r.entries, func(_ string, e *limiterEntry) bool {
			return now.Sub(e.lastSeen) > e.window
		})
		r.nextSweep = now.Add(time.Minute)
	}
	e, ok := r.entries[key]
	if !ok {
		e = &limiterEntry{
			limiter: rate.NewLimiter(rate.Every(window/time.Duration(limit)), limit),
			window:  window,
		}
		r.entries[key] = e
	}
	e.lastSeen = now
	lim := e.limiter
	r.mu.Unlock()

	return lim.AllowN(now, 1)
}
