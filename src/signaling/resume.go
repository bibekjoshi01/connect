package signaling

import "time"

const resumeTimeout = 10 * time.Second

// interruptMedia opens one fixed grace window for an established call. Repeated
// disconnects cannot extend it or the original four-hour call deadline.
// The service mutex must be held. Fresh media starts a fresh RTP source/epoch.
func (s *Service) interruptMedia(c *call, now time.Time) {
	if c.resumeUntil.IsZero() {
		c.resumeUntil = now.Add(resumeTimeout)
		c.version++
	}
	for _, p := range []*peer{c.caller, c.callee} {
		if p.media != nil {
			stopMedia(p.media)
			p.media = nil
		}
	}
	s.notify(c)
}

func (s *Service) detachEstablished(p *peer, c *call, now time.Time) bool {
	if c == nil || c.state != "connected" || s.closed || (c.caller != p && c.callee != p) {
		return false
	}
	s.interruptMedia(c, now)
	holder := &peer{profile: p.profile, sessionTag: p.sessionTag, callID: c.id,
		virtual: true, virtualUntil: c.resumeUntil, out: make(chan Event, 32), done: make(chan struct{})}
	s.peers[p.profile.CIDN] = holder
	if c.caller == p {
		c.caller = holder
	} else {
		c.callee = holder
	}
	stop(p)
	return true
}

// Authentication failures fail closed rather than offering network resumption.
func (s *Service) invalidatePeer(p *peer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.peers[p.profile.CIDN] != p {
		return
	}
	if c := s.calls[p.callID]; c != nil && c.state != "ended" {
		s.end(c, "disconnected", time.Now())
	}
}
