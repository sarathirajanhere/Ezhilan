package failover

import (
	"errors"
	"sync"
	"time"
)

// ProviderStatus represents the health status of a provider.
type ProviderStatus string

const (
	ProviderStatusHealthy   ProviderStatus = "healthy"
	ProviderStatusDegraded  ProviderStatus = "degraded"
	ProviderStatusUnhealthy ProviderStatus = "unhealthy"
)

// ProviderInfo represents information about a provider.
type ProviderInfo struct {
	Name       string         `json:"name"`
	Priority   int            `json:"priority"`       // lower = higher priority
	Status     ProviderStatus `json:"status"`
	LastError  string         `json:"last_error,omitempty"`
	LastCheck  time.Time      `json:"last_check"`
	FailCount  int            `json:"fail_count"`
	SuccessCount int          `json:"success_count"`
}

// FailoverManager manages provider failover logic.
type FailoverManager struct {
	providers map[string]*ProviderInfo
	mu        sync.RWMutex
}

// NewFailoverManager creates a new failover manager.
func NewFailoverManager() *FailoverManager {
	return &FailoverManager{
		providers: make(map[string]*ProviderInfo),
	}
}

// AddProvider adds a provider to the failover manager.
func (fm *FailoverManager) AddProvider(name string, priority int) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	fm.providers[name] = &ProviderInfo{
		Name:     name,
		Priority: priority,
		Status:   ProviderStatusHealthy,
		LastCheck: time.Now(),
	}
}

// GetHealthyProvider returns the highest priority healthy provider.
func (fm *FailoverManager) GetHealthyProvider() *ProviderInfo {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	var best *ProviderInfo
	for _, p := range fm.providers {
		if p.Status == ProviderStatusHealthy {
			if best == nil || p.Priority < best.Priority {
				best = p
			}
		}
	}
	return best
}

// GetAnyProvider returns any available provider (healthy or degraded).
func (fm *FailoverManager) GetAnyProvider() *ProviderInfo {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	var best *ProviderInfo
	for _, p := range fm.providers {
		if p.Status == ProviderStatusHealthy || p.Status == ProviderStatusDegraded {
			if best == nil || p.Priority < best.Priority {
				best = p
			}
		}
	}
	return best
}

// RecordSuccess records a successful call to a provider.
func (fm *FailoverManager) RecordSuccess(name string) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	p, exists := fm.providers[name]
	if !exists {
		return
	}
	p.SuccessCount++
	if p.Status == ProviderStatusDegraded && p.SuccessCount >= 3 {
		p.Status = ProviderStatusHealthy
		p.FailCount = 0
	}
}

// RecordFailure records a failed call to a provider.
func (fm *FailoverManager) RecordFailure(name string, err error) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	p, exists := fm.providers[name]
	if !exists {
		return
	}

	p.FailCount++
	p.LastError = err.Error()
	p.LastCheck = time.Now()

	if p.FailCount >= 3 {
		p.Status = ProviderStatusUnhealthy
	} else if p.FailCount >= 1 {
		p.Status = ProviderStatusDegraded
	}
}

// GetAllProviders returns all providers sorted by priority.
func (fm *FailoverManager) GetAllProviders() []*ProviderInfo {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	providers := make([]*ProviderInfo, 0, len(fm.providers))
	for _, p := range fm.providers {
		providers = append(providers, p)
	}

	// Sort by priority (lower = higher priority)
	for i := 0; i < len(providers); i++ {
		for j := i + 1; j < len(providers); j++ {
			if providers[j].Priority < providers[i].Priority {
				providers[i], providers[j] = providers[j], providers[i]
			}
		}
	}
	return providers
}

// GetStatus returns the status of a specific provider.
func (fm *FailoverManager) GetStatus(name string) (ProviderStatus, bool) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	p, exists := fm.providers[name]
	if !exists {
		return "", false
	}
	return p.Status, true
}

// ExecuteWithFailover executes a function, trying providers in priority order on failure.
func (fm *FailoverManager) ExecuteWithFailover(fn func(providerName string) error) error {
	fm.mu.RLock()
	providers := fm.GetAllProviders()
	fm.mu.RUnlock()

	if len(providers) == 0 {
		return errors.New("no providers available")
	}

	var lastErr error
	for _, p := range providers {
		if p.Status == ProviderStatusUnhealthy {
			continue
		}

		err := fn(p.Name)
		if err == nil {
			fm.RecordSuccess(p.Name)
			return nil
		}

		lastErr = err
		fm.RecordFailure(p.Name, err)
	}

	if lastErr != nil {
		return lastErr
	}
	return errors.New("all providers are unhealthy")
}
