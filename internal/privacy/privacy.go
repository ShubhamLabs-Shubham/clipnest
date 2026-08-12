package privacy

import "sync"

// PrivacyManager handles the paused/recording state of clipboard collection.
type PrivacyManager struct {
	mu     sync.RWMutex
	paused bool
}

// NewPrivacyManager creates a new PrivacyManager instance.
func NewPrivacyManager(initialPaused bool) *PrivacyManager {
	return &PrivacyManager{
		paused: initialPaused,
	}
}

// Pause disables clipboard logging.
func (p *PrivacyManager) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paused = true
}

// Resume enables clipboard logging.
func (p *PrivacyManager) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paused = false
}

// IsPaused returns true if clipboard logging is currently suspended.
func (p *PrivacyManager) IsPaused() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.paused
}
