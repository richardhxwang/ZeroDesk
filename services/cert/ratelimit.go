package main

import (
	"sync"
	"time"
)

// limiter allows at most limit events per key within window (sliding log).
// State is in memory, so a restart resets it; the limits protect against
// floods, not against a determined client that waits for a restart.
type limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(limit int, window time.Duration) *limiter {
	return &limiter{limit: limit, window: window, hits: map[string][]time.Time{}}
}

// Allow records an event for key at now and reports whether it is within the limit.
func (l *limiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := keepAfter(l.hits[key], now.Add(-l.window))
	if len(h) >= l.limit {
		l.hits[key] = h
		return false
	}
	l.hits[key] = append(h, now)
	return true
}

// Prune drops keys with no events inside the window.
func (l *limiter) Prune(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, h := range l.hits {
		if h = keepAfter(h, now.Add(-l.window)); len(h) == 0 {
			delete(l.hits, k)
		} else {
			l.hits[k] = h
		}
	}
}

func keepAfter(h []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(h) && !h[i].After(cutoff) {
		i++
	}
	return h[i:]
}
