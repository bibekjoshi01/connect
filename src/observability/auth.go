package observability

import (
	"log/slog"
	"sync"
	"time"

	"connect.local/api/src/accounts"
)

// AuthMonitor accepts only fixed event/outcome enums. No request data is logged.
// Counters include every event; repeated failures are sampled to bound log volume.
type AuthMonitor struct {
	logger  *slog.Logger
	metrics *Metrics
	now     func() time.Time
	mu      sync.Mutex
	last    [accounts.EventCount][accounts.OutcomeCount]time.Time
	skipped [accounts.EventCount][accounts.OutcomeCount]uint64
}

func NewAuthMonitor(logger *slog.Logger, metrics *Metrics) *AuthMonitor {
	return &AuthMonitor{logger: logger, metrics: metrics, now: time.Now}
}

func (m *AuthMonitor) ObserveAuth(event accounts.Event, outcome accounts.Outcome) {
	if event >= accounts.EventCount || outcome >= accounts.OutcomeCount {
		return
	}
	if m.metrics != nil {
		m.metrics.auth[event][outcome].Add(1)
	}
	if m.logger == nil || event == accounts.EventSessionValidation && outcome == accounts.OutcomeSuccess {
		return
	}
	if outcome == accounts.OutcomeSuccess {
		m.logger.Info("auth event", "event", event.String(), "outcome", outcome.String())
		return
	}
	m.mu.Lock()
	now := m.now()
	if !m.last[event][outcome].IsZero() && now.Sub(m.last[event][outcome]) < time.Minute {
		m.skipped[event][outcome]++
		count := m.skipped[event][outcome] + 1
		m.mu.Unlock()
		if count == 10 {
			m.logger.Warn("auth failure burst", "event", event.String(), "outcome", outcome.String(), "count", count)
		}
		return
	}
	skipped := m.skipped[event][outcome]
	m.last[event][outcome] = now
	m.skipped[event][outcome] = 0
	m.mu.Unlock()
	m.logger.Warn("auth event", "event", event.String(), "outcome", outcome.String(), "suppressed", skipped)
}
