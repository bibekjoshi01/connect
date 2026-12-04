package signaling

import (
	"context"
	"time"

	"connect.local/api/src/accounts"
)

type Wakeup interface {
	PushTarget(context.Context, string) (accounts.PushTarget, error)
	Send(context.Context, accounts.PushTarget, string, accounts.Profile, time.Time, bool) error
}
type wakeJob struct {
	target   accounts.PushTarget
	id       string
	caller   accounts.Profile
	deadline time.Time
	ended    bool
}

func (s *Service) SetWakeup(w Wakeup) { s.wakeup = w }
func (s *Service) prepareCallee(ctx context.Context, cidn string) {
	if s.wakeup == nil || !accounts.ValidCIDN(cidn) {
		return
	}
	lookup, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	target, err := s.wakeup.PushTarget(lookup, cidn)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.peers[cidn]
	if p == nil {
		if len(s.peers) >= maxPeers || s.closed {
			return
		}
		p = &peer{profile: target.Profile, sessionTag: target.SessionTag, virtual: true, virtualUntil: time.Now().Add(30 * time.Second), out: make(chan Event, 32), done: make(chan struct{})}
		s.peers[cidn] = p
	}
	if p.sessionTag == target.SessionTag {
		p.pushTarget = &target
	}
}
func (s *Service) notifyWake(p *peer) {
	if s.wakeup == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.calls[p.callID]
	if c == nil || c.caller != p || c.state != "ringing" || c.pushRequested || c.callee.pushTarget == nil {
		return
	}
	c.pushRequested = true
	c.wakeTarget = c.callee.pushTarget
	select {
	case s.wakeJobs <- wakeJob{target: *c.wakeTarget, id: c.id, caller: p.profile, deadline: c.deadline}:
	default:
		if c.callee.virtual {
			s.end(c, "disconnected", time.Now())
		}
	}
}
func (s *Service) runWakeups(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-s.wakeJobs:
			if time.Now().After(job.deadline) {
				continue
			}
			send, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = s.wakeup.Send(send, job.target, job.id, job.caller, job.deadline, job.ended)
			cancel()
		}
	}
}
func tokenTag(raw string) [32]byte {
	var tag [32]byte
	digest, _ := accounts.Digest(raw)
	copy(tag[:], digest)
	return tag
}
