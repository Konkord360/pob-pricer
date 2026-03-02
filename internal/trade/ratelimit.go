package trade

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RateLimiter handles PoE Trade API rate limiting based on response headers.
type RateLimiter struct {
	mu    sync.Mutex
	rules []rateRule
}

type rateRule struct {
	maxHits int
	period  time.Duration
	penalty time.Duration
	hits    []time.Time
}

// NewRateLimiter creates a rate limiter with conservative defaults.
// Actual limits are updated from response headers.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		rules: []rateRule{
			{maxHits: 8, period: 6 * time.Second, penalty: 60 * time.Second},
			{maxHits: 12, period: 15 * time.Second, penalty: 300 * time.Second},
		},
	}
}

// Wait blocks until a request can be safely made.
func (rl *RateLimiter) Wait() {
	for {
		rl.mu.Lock()
		now := time.Now()
		canProceed := true

		for i := range rl.rules {
			rule := &rl.rules[i]
			// Remove old hits outside the period window
			cutoff := now.Add(-rule.period)
			newHits := make([]time.Time, 0, len(rule.hits))
			for _, t := range rule.hits {
				if t.After(cutoff) {
					newHits = append(newHits, t)
				}
			}
			rule.hits = newHits

			// Check if we're at the limit
			if len(rule.hits) >= rule.maxHits-1 { // Leave 1 buffer
				canProceed = false
				break
			}
		}

		if canProceed {
			// Record this hit
			for i := range rl.rules {
				rl.rules[i].hits = append(rl.rules[i].hits, now)
			}
			rl.mu.Unlock()
			return
		}

		rl.mu.Unlock()
		time.Sleep(500 * time.Millisecond)
	}
}

// UpdateFromHeaders updates rate limit rules from HTTP response headers.
// Headers look like: X-Rate-Limit-Ip: 12:4:60,16:12:300
func (rl *RateLimiter) UpdateFromHeaders(header http.Header) {
	// Look for X-Rate-Limit-Ip or X-Rate-Limit-Account headers
	for _, key := range []string{"X-Rate-Limit-Ip", "X-Rate-Limit-Account"} {
		limitStr := header.Get(key)
		if limitStr == "" {
			continue
		}

		rules, err := parseRateLimitHeader(limitStr)
		if err != nil {
			continue
		}

		rl.mu.Lock()
		// Preserve existing hit counts but update limits
		newRules := make([]rateRule, len(rules))
		for i, r := range rules {
			newRules[i] = r
			// Copy over existing hits if we have a matching rule
			if i < len(rl.rules) {
				newRules[i].hits = rl.rules[i].hits
			}
		}
		rl.rules = newRules
		rl.mu.Unlock()
		return
	}
}

// HandleRetryAfter sleeps if a 429 response includes a Retry-After header.
func (rl *RateLimiter) HandleRetryAfter(header http.Header) time.Duration {
	retryStr := header.Get("Retry-After")
	if retryStr == "" {
		return 60 * time.Second // Default backoff
	}

	seconds, err := strconv.Atoi(retryStr)
	if err != nil {
		return 60 * time.Second
	}

	return time.Duration(seconds) * time.Second
}

// parseRateLimitHeader parses "12:4:60,16:12:300" into rate rules.
func parseRateLimitHeader(s string) ([]rateRule, error) {
	parts := strings.Split(s, ",")
	var rules []rateRule

	for _, part := range parts {
		fields := strings.Split(strings.TrimSpace(part), ":")
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid rate limit part: %s", part)
		}

		maxHits, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, err
		}
		period, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, err
		}
		penalty, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, err
		}

		rules = append(rules, rateRule{
			maxHits: maxHits,
			period:  time.Duration(period) * time.Second,
			penalty: time.Duration(penalty) * time.Second,
		})
	}

	return rules, nil
}
