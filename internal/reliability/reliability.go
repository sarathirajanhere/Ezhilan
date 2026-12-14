package reliability

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// CircuitState represents the state of a circuit breaker.
type CircuitState string

const (
	CircuitStateClosed   CircuitState = "closed"   // normal operation
	CircuitStateOpen     CircuitState = "open"     // failing, reject requests
	CircuitStateHalfOpen CircuitState = "half_open" // testing if recovered
)

// RetryConfig configures retry behavior.
type RetryConfig struct {
	MaxRetries      int           `json:"max_retries"`
	InitialBackoff  time.Duration `json:"initial_backoff"`
	MaxBackoff      time.Duration `json:"max_backoff"`
	BackoffMultiplier float64   `json:"backoff_multiplier"`
	Jitter          bool          `json:"jitter"`
}

// DefaultRetryConfig returns sensible defaults.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:         3,
		InitialBackoff:     1 * time.Second,
		MaxBackoff:         30 * time.Second,
		BackoffMultiplier:  2.0,
		Jitter:             true,
	}
}

// CircuitConfig configures circuit breaker behavior.
type CircuitConfig struct {
	FailureThreshold  int           `json:"failure_threshold"`   // consecutive failures to open
	SuccessThreshold  int           `json:"success_threshold"`   // consecutive successes to close
	Timeout           time.Duration `json:"timeout"`             // how long to stay open before half-open
	MinRequests       int           `json:"min_requests"`        // min requests before evaluating
}

// DefaultCircuitConfig returns sensible defaults.
func DefaultCircuitConfig() CircuitConfig {
	return CircuitConfig{
		FailureThreshold:  5,
		SuccessThreshold:  3,
		Timeout:           30 * time.Second,
		MinRequests:       10,
	}
}

// RetryResult represents the outcome of a retry operation.
type RetryResult struct {
	Success    bool   `json:"success"`
	Attempts   int    `json:"attempts"`
	LastError  error  `json:"last_error,omitempty"`
	TotalTime  time.Duration `json:"total_time"`
}

// RetryableFunc is a function that can be retried.
type RetryableFunc func() error

// RetryWithBackoff executes a function with exponential backoff retries.
func RetryWithBackoff(fn RetryableFunc, config RetryConfig) RetryResult {
	result := RetryResult{}
	start := time.Now()

	var lastErr error
	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		result.Attempts = attempt + 1

		err := fn()
		if err == nil {
			result.Success = true
			result.TotalTime = time.Since(start)
			return result
		}

		lastErr = err

		// Check if we should retry
		if attempt < config.MaxRetries {
			backoff := calculateBackoff(attempt, config)
			time.Sleep(backoff)
		}
	}

	result.Success = false
	result.LastError = lastErr
	result.TotalTime = time.Since(start)
	return result
}

// calculateBackoff calculates the backoff duration with optional jitter.
func calculateBackoff(attempt int, config RetryConfig) time.Duration {
	backoff := float64(config.InitialBackoff)
	for i := 0; i < attempt; i++ {
		backoff *= config.BackoffMultiplier
	}
	if backoff > float64(config.MaxBackoff) {
		backoff = float64(config.MaxBackoff)
	}

	if config.Jitter {
		// Add ±25% jitter
		jitter := backoff * 0.25
		jitterInt := int64(jitter)
		if jitterInt > 0 {
			randVal := time.Now().UnixNano() % jitterInt
			backoff = backoff - jitter/2 + float64(randVal)
		}
	}

	if backoff < 0 {
		backoff = 0
	}
	return time.Duration(backoff)
}

// IsRetryableError checks if an error is worth retrying.
func IsRetryableError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	retryableKeywords := []string{
		"timeout", "deadline", "connection refused", "connection reset",
		"network is down", "temporary failure", "rate limit", "rate_limit",
		"too many requests", "429", "502", "503", "504",
		"context deadline", "i/o timeout",
	}
	msgLower := strings.ToLower(msg)
	for _, kw := range retryableKeywords {
		if strings.Contains(msgLower, kw) {
			return true
		}
	}
	return false
}

// CircuitBreaker implements a circuit breaker pattern.
type CircuitBreaker struct {
	config     CircuitConfig
	state      CircuitState
	failures   int
	successes  int
	lastFailure time.Time
	mu         sync.Mutex
}

// NewCircuitBreaker creates a new circuit breaker.
func NewCircuitBreaker(config CircuitConfig) *CircuitBreaker {
	return &CircuitBreaker{
		config:   config,
		state:    CircuitStateClosed,
	}
}

// Execute executes a function through the circuit breaker.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	cb.mu.Lock()

	// Check circuit state
	switch cb.state {
	case CircuitStateOpen:
		// Check if timeout has passed to move to half-open
		if time.Since(cb.lastFailure) >= cb.config.Timeout {
			cb.state = CircuitStateHalfOpen
			cb.successes = 0
			cb.failures = 0
		} else {
			cb.mu.Unlock()
			return errors.New("circuit breaker is open")
		}
	case CircuitStateHalfOpen:
		// Allow limited requests through
	}

	cb.mu.Unlock()

	// Execute the function
	err := fn()

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.failures++
		cb.lastFailure = time.Now()

		if cb.state == CircuitStateHalfOpen {
			// Failure during half-open, go back to open
			cb.state = CircuitStateOpen
		} else if cb.state == CircuitStateClosed && cb.failures >= cb.config.FailureThreshold {
			cb.state = CircuitStateOpen
		}
		return err
	}

	cb.successes++

	if cb.state == CircuitStateHalfOpen && cb.successes >= cb.config.SuccessThreshold {
		cb.state = CircuitStateClosed
		cb.failures = 0
	}

	return nil
}

// State returns the current circuit state.
func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Failures returns the current failure count.
func (cb *CircuitBreaker) Failures() int {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.failures
}

// ReliabilityManager manages reliability settings including circuit breaker and retry config.
type ReliabilityManager struct {
	circuitBreaker *CircuitBreaker
	retryConfig    RetryConfig
}

// NewReliabilityManager creates a new reliability manager.
func NewReliabilityManager() *ReliabilityManager {
	return &ReliabilityManager{
		circuitBreaker: NewCircuitBreaker(DefaultCircuitConfig()),
		retryConfig:    DefaultRetryConfig(),
	}
}

// ExecuteWithRetry executes a function with retry logic.
func (rm *ReliabilityManager) ExecuteWithRetry(fn RetryableFunc) RetryResult {
	return RetryWithBackoff(fn, rm.retryConfig)
}

// ExecuteWithCircuit executes a function through the circuit breaker.
func (rm *ReliabilityManager) ExecuteWithCircuit(fn func() error) error {
	return rm.circuitBreaker.Execute(fn)
}

// State returns the current circuit breaker state.
func (rm *ReliabilityManager) State() CircuitState {
	return rm.circuitBreaker.State()
}

// Failures returns the current failure count.
func (rm *ReliabilityManager) Failures() int {
	return rm.circuitBreaker.Failures()
}

// GetConfig returns the current retry config.
func (rm *ReliabilityManager) GetConfig() RetryConfig {
	return rm.retryConfig
}

// SetConfig updates the retry config.
func (rm *ReliabilityManager) SetConfig(config RetryConfig) {
	rm.retryConfig = config
}

// GetRetryConfig returns a copy of the retry config.
func (rm *ReliabilityManager) GetRetryConfig() RetryConfig {
	return rm.retryConfig
}
