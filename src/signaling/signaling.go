// Package signaling owns bounded, process-local call control. Voice frames use an authenticated, bounded relay.
package signaling

import (
	"context"
	"crypto/sha256"
	"sync"
	"time"

	"connect.local/api/src/accounts"
	"github.com/google/uuid"
)

const Subprotocol = "connect.signaling.v1"

const (
	maxPeers     = 1024
	maxCalls     = 2048
	maxQuotas    = 4096
	ringTimeout  = 30 * time.Second
	setupTimeout = 2 * time.Minute
	retainEnded  = time.Minute
)

type Authenticate func(context.Context, string) (accounts.Profile, error)

type Command struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	ToCIDN    string `json:"to_cidn,omitempty"`
	CallID    string `json:"call_id,omitempty"`
}
type Identity struct {
	CIDN     string `json:"cidn"`
	Username string `json:"username"`
}
type Snapshot struct {
	ID         string    `json:"id"`
	Version    int       `json:"version"`
	State      string    `json:"state"`
	Direction  string    `json:"direction"`
	Peer       Identity  `json:"peer"`
	DeadlineAt time.Time `json:"deadline_at"`
	Reason     string    `json:"reason,omitempty"`
}
type Event struct {
	Type      string    `json:"type"`
	RequestID string    `json:"request_id,omitempty"`
	CallID    string    `json:"call_id,omitempty"`
	Error     string    `json:"error,omitempty"`
	Call      *Snapshot `json:"call,omitempty"`
}
type peer struct {
	profile      accounts.Profile
	out          chan Event
	done         chan struct{}
	stopped      bool
	callID       string
	sessionTag   [sha256.Size]byte
	media        *mediaPeer
	virtual      bool
	virtualUntil time.Time
	pushTarget   *accounts.PushTarget
}
type call struct {
	id             string
	caller, callee *peer
	state, reason  string
	version        int
	deadline       time.Time
	resumeUntil    time.Time
	pushRequested  bool
	wakeTarget     *accounts.PushTarget
}
type quota struct {
	window                         time.Time
	connections, commands, invites int
}

type Service struct {
	auth        Authenticate
	development bool
	mu          sync.Mutex
	peers       map[string]*peer
	calls       map[string]*call
	quotas      map[string]*quota
	closed      bool
	wakeup      Wakeup
	wakeJobs    chan wakeJob
}

func New(auth Authenticate, development bool) *Service {
	return &Service{auth: auth, development: development, peers: make(map[string]*peer), calls: make(map[string]*call), quotas: make(map[string]*quota), wakeJobs: make(chan wakeJob, 32)}
}

// Run expires calls even when no participant sends another command.
func (s *Service) Run(ctx context.Context) {
	var workers sync.WaitGroup
	if s.wakeup != nil {
		for range 4 {
			workers.Add(1)
			go func() { defer workers.Done(); s.runWakeups(ctx) }()
		}
	}
	defer workers.Wait()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	defer s.Close()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.mu.Lock()
			s.expire(now)
			s.mu.Unlock()
		}
	}
}
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for _, c := range s.calls {
		if c.state != "ended" {
			s.end(c, "server_shutdown", time.Now())
		}
	}
	for _, p := range s.peers {
		stop(p)
	}
}
func stop(p *peer) {
	if !p.stopped {
		p.stopped = true
		close(p.done)
	}
}
func emit(p *peer, event Event) {
	if p.stopped {
		return
	}
	select {
	case p.out <- event:
	default:
		stop(p)
	}
}
func (s *Service) quota(cidn string, now time.Time) *quota {
	q := s.quotas[cidn]
	if q == nil {
		if len(s.quotas) >= maxQuotas {
			return nil
		}
		q = &quota{window: now}
		s.quotas[cidn] = q
	} else if !now.Before(q.window.Add(time.Minute)) {
		*q = quota{window: now}
	}
	return q
}
func (s *Service) join(profile accounts.Profile, now time.Time) (*peer, string) {
	return s.joinAuthenticated(profile, [32]byte{}, now)
}
func (s *Service) joinAuthenticated(profile accounts.Profile, tag [32]byte, now time.Time) (*peer, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, "unavailable"
	}
	s.expire(now)
	q := s.quota(profile.CIDN, now)
	if q == nil || q.connections >= 10 {
		return nil, "rate_limited"
	}
	q.connections++
	old := s.peers[profile.CIDN]
	if old == nil && len(s.peers) >= maxPeers {
		return nil, "unavailable"
	}
	var pending *call
	if old != nil && old.sessionTag == tag {
		if c := s.calls[old.callID]; c != nil {
			if old.virtual && c.state == "ringing" && c.callee == old {
				pending = c
			} else if c.state == "connected" && (c.caller == old || c.callee == old) {
				s.interruptMedia(c, now)
				pending = c
			}
			if pending != nil {
				stop(old)
			}
		}
	}
	if old != nil && pending == nil {
		if c := s.calls[old.callID]; c != nil && c.state != "ended" {
			s.end(c, "disconnected", now)
		}
		s.disconnect(old, now)
	}
	p := &peer{profile: profile, sessionTag: tag, out: make(chan Event, 32), done: make(chan struct{})}
	s.peers[profile.CIDN] = p
	emit(p, Event{Type: "ready"})
	if pending != nil {
		if pending.caller == old {
			pending.caller = p
		} else {
			pending.callee = p
		}
		p.callID = pending.id
		pending.version++
		s.notify(pending)
	}
	return p, ""
}
func (s *Service) leave(p *peer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.disconnect(p, time.Now())
}
func (s *Service) disconnect(p *peer, now time.Time) {
	if s.peers[p.profile.CIDN] != p {
		stop(p)
		return
	}
	if s.detachEstablished(p, s.calls[p.callID], now) {
		return
	}
	if c := s.calls[p.callID]; c != nil && c.state == "ringing" && c.callee == p && c.wakeTarget != nil && !p.virtual && !s.closed {
		placeholder := &peer{profile: p.profile, sessionTag: p.sessionTag, virtual: true, pushTarget: c.wakeTarget,
			callID: c.id, out: make(chan Event, 32), done: make(chan struct{})}
		s.peers[p.profile.CIDN] = placeholder
		c.callee = placeholder
		stop(p)
		return
	}
	if c := s.calls[p.callID]; c != nil && c.state != "ended" {
		s.end(c, "disconnected", now)
	}
	if s.peers[p.profile.CIDN] == p {
		delete(s.peers, p.profile.CIDN)
	}
	stop(p)
}
func (s *Service) snapshot(c *call, p *peer) Snapshot {
	other, direction := c.callee, "outgoing"
	if p == c.callee {
		other, direction = c.caller, "incoming"
	}
	return Snapshot{ID: c.id, Version: c.version, State: c.state, Direction: direction, Peer: Identity{CIDN: other.profile.CIDN, Username: other.profile.Username}, DeadlineAt: c.deadline, Reason: c.reason}
}
func (s *Service) notify(c *call) {
	for _, p := range []*peer{c.caller, c.callee} {
		v := s.snapshot(c, p)
		emit(p, Event{Type: "call", Call: &v})
	}
}
func (s *Service) end(c *call, reason string, now time.Time) {
	c.state, c.reason, c.deadline = "ended", reason, now.Add(retainEnded)
	c.version++
	for _, p := range []*peer{c.caller, c.callee} {
		if p.callID == c.id {
			p.callID = ""
		}
		if p.media != nil && p.media.callID == c.id {
			stopMedia(p.media)
			p.media = nil
		}
	}
	if c.wakeTarget != nil && s.wakeup != nil {
		select {
		case s.wakeJobs <- wakeJob{target: *c.wakeTarget, id: c.id, caller: c.caller.profile, deadline: now.Add(30 * time.Second), ended: true}:
		default:
		}
	}
	for _, p := range []*peer{c.caller, c.callee} {
		if p.virtual {
			if s.peers[p.profile.CIDN] == p {
				delete(s.peers, p.profile.CIDN)
			}
			stop(p)
		}
	}
	s.notify(c)
}
func (s *Service) expire(now time.Time) {
	for id, c := range s.calls {
		if c.state != "ended" && !c.resumeUntil.IsZero() && !now.Before(c.resumeUntil) {
			s.end(c, "disconnected", now)
		}
		if now.Before(c.deadline) {
			continue
		}
		switch c.state {
		case "ringing":
			s.end(c, "no_answer", now)
		case "accepted":
			s.end(c, "setup_timeout", now)
		case "connected":
			s.end(c, "hangup", now)
		case "ended":
			delete(s.calls, id)
		}
	}
	for cidn, p := range s.peers {
		if p.virtual && p.callID == "" && !now.Before(p.virtualUntil) {
			stop(p)
			delete(s.peers, cidn)
		}
	}
	for cidn, q := range s.quotas {
		if !now.Before(q.window.Add(time.Minute)) && s.peers[cidn] == nil {
			delete(s.quotas, cidn)
		}
	}
}
func (s *Service) command(p *peer, cmd Command, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.stopped || s.closed || s.peers[p.profile.CIDN] != p {
		return
	}
	s.expire(now)
	fail := func(code string) { emit(p, Event{Type: "error", RequestID: cmd.RequestID, Error: code}) }
	q := s.quota(p.profile.CIDN, now)
	if q == nil || q.commands >= 60 {
		fail("rate_limited")
		return
	}
	q.commands++
	if cmd.Type == "invite" {
		if !accounts.ValidCIDN(cmd.ToCIDN) || cmd.ToCIDN == p.profile.CIDN {
			fail("invalid_request")
			return
		}
		if q.invites >= 6 {
			fail("rate_limited")
			return
		}
		q.invites++
		other := s.peers[cmd.ToCIDN]
		if other == nil || other.stopped {
			fail("unavailable")
			return
		}
		if p.callID != "" || other.callID != "" {
			fail("busy")
			return
		}
		if len(s.calls) >= maxCalls {
			fail("unavailable")
			return
		}
		c := &call{id: uuid.NewString(), caller: p, callee: other, state: "ringing", version: 1, deadline: now.Add(ringTimeout)}
		s.calls[c.id] = c
		p.callID, other.callID = c.id, c.id
		s.notify(c)
		emit(p, Event{Type: "ack", RequestID: cmd.RequestID, CallID: c.id})
		return
	}
	c := s.calls[cmd.CallID]
	if c == nil || (c.caller != p && c.callee != p) {
		fail("not_found")
		return
	}
	terminal := cmd.Type == "hangup" || cmd.Type == "cancel" || cmd.Type == "reject"
	if c.state == "ended" && terminal {
		v := s.snapshot(c, p)
		emit(p, Event{Type: "call", Call: &v})
		emit(p, Event{Type: "ack", RequestID: cmd.RequestID, CallID: c.id})
		return
	}
	switch {
	case cmd.Type == "accept" && c.callee == p && c.state == "ringing":
		c.state, c.deadline = "accepted", now.Add(setupTimeout)
		c.version++
		s.notify(c)
	case cmd.Type == "reject" && c.callee == p && c.state == "ringing":
		s.end(c, "rejected", now)
	case cmd.Type == "cancel" && c.caller == p && c.state == "ringing":
		s.end(c, "cancelled", now)
	case cmd.Type == "hangup" && (c.state == "accepted" || c.state == "connected"):
		s.end(c, "hangup", now)
	default:
		fail("conflict")
		return
	}
	emit(p, Event{Type: "ack", RequestID: cmd.RequestID, CallID: c.id})
}
