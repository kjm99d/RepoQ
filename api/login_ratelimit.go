package api

import (
	"strings"
	"sync"
	"time"
)

const (
	loginRateWindow      = time.Minute
	loginRateMaxFailures = 5
)

type loginRateLimiter struct {
	mu      sync.Mutex
	clock   func() time.Time
	entries map[string][]time.Time
}

func newLoginRateLimiter() *loginRateLimiter {
	return &loginRateLimiter{
		clock:   time.Now,
		entries: make(map[string][]time.Time),
	}
}

func loginRateKey(ip, username string) string {
	return strings.ToLower(strings.TrimSpace(username)) + "|" + ip
}

func (l *loginRateLimiter) Allow(ip, username string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := loginRateKey(ip, username)
	now := l.clock()
	cutoff := now.Add(-loginRateWindow)
	hits := l.entries[key]
	kept := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	l.entries[key] = kept
	if len(kept) >= loginRateMaxFailures {
		retryAfter := loginRateWindow - now.Sub(kept[0])
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}
	return true, 0
}

func (l *loginRateLimiter) RecordFailure(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := loginRateKey(ip, username)
	now := l.clock()
	cutoff := now.Add(-loginRateWindow)
	hits := l.entries[key]
	kept := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	l.entries[key] = append(kept, now)
}

func (l *loginRateLimiter) Reset(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, loginRateKey(ip, username))
}
