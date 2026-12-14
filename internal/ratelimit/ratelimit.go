package ratelimit

import (
	"errors"
	"sync"
	"time"
)

// RateLimiter implements a token bucket rate limiter.
type RateLimiter struct {
	rate       float64      // tokens per second
	burst      int          // max burst size
	tokens     float64      // current tokens
	lastUpdate time.Time    // last time tokens were updated
	mu         sync.Mutex
}

// NewRateLimiter creates a new rate limiter.
func NewRateLimiter(rate float64, burst int) *RateLimiter {
	return &RateLimiter{
		rate:       rate,
		burst:      burst,
		tokens:     float64(burst),
		lastUpdate: time.Now(),
	}
}

// Allow checks if a request can proceed and consumes a token.
func (rl *RateLimiter) Allow() bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(rl.lastUpdate).Seconds()
	rl.lastUpdate = now

	// Add tokens based on elapsed time
	rl.tokens += elapsed * rl.rate
	if rl.tokens > float64(rl.burst) {
		rl.tokens = float64(rl.burst)
	}

	if rl.tokens >= 1.0 {
		rl.tokens--
		return true
	}
	return false
}

// Wait blocks until a token is available, up to the given timeout.
func (rl *RateLimiter) Wait(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if rl.Allow() {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("rate limit timeout")
}

// SetRate updates the rate limit dynamically.
func (rl *RateLimiter) SetRate(rate float64) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.rate = rate
}

// SetBurst updates the burst size dynamically.
func (rl *RateLimiter) SetBurst(burst int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.burst = burst
	if rl.tokens > float64(burst) {
		rl.tokens = float64(burst)
	}
}

// Tokens returns the current number of available tokens.
func (rl *RateLimiter) Tokens() float64 {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(rl.lastUpdate).Seconds()
	rl.tokens += elapsed * rl.rate
	rl.lastUpdate = now
	if rl.tokens > float64(rl.burst) {
		rl.tokens = float64(rl.burst)
	}
	return rl.tokens
}

// ProviderRateLimiter manages rate limits per provider.
type ProviderRateLimiter struct {
	limiters map[string]*RateLimiter
	mu       sync.RWMutex
}

// NewProviderRateLimiter creates a new provider rate limiter.
func NewProviderRateLimiter() *ProviderRateLimiter {
	return &ProviderRateLimiter{
		limiters: make(map[string]*RateLimiter),
	}
}

// AddProvider adds a rate limiter for a provider.
func (prl *ProviderRateLimiter) AddProvider(name string, rate float64, burst int) {
	prl.mu.Lock()
	defer prl.mu.Unlock()
	prl.limiters[name] = NewRateLimiter(rate, burst)
}

// Allow checks if a request to the given provider can proceed.
func (prl *ProviderRateLimiter) Allow(providerName string) bool {
	prl.mu.RLock()
	rl, exists := prl.limiters[providerName]
	prl.mu.RUnlock()

	if !exists {
		return true // no limit configured, allow
	}
	return rl.Allow()
}

// Wait blocks until a token is available for the provider.
func (prl *ProviderRateLimiter) Wait(providerName string, timeout time.Duration) error {
	prl.mu.RLock()
	rl, exists := prl.limiters[providerName]
	prl.mu.RUnlock()

	if !exists {
		return nil // no limit configured, allow immediately
	}
	return rl.Wait(timeout)
}

// GetTokens returns the available tokens for a provider.
func (prl *ProviderRateLimiter) GetTokens(providerName string) float64 {
	prl.mu.RLock()
	rl, exists := prl.limiters[providerName]
	prl.mu.RUnlock()

	if !exists {
		return 0
	}
	return rl.Tokens()
}
