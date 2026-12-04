package signaling

import (
	"context"
	"encoding/binary"
	"net/http"
	"time"

	"connect.local/api/src/accounts"
	"github.com/coder/websocket"
)

const MediaSubprotocol = "connect.media.v1"
const mediaBytes = 172

type mediaPeer struct {
	owner           *peer
	callID          string
	out             chan []byte
	done            chan struct{}
	stopped         bool
	terminal        bool
	lastPacket      time.Time
	initialized     bool
	sequence        uint16
	timestamp, ssrc uint32
}

func stopMedia(m *mediaPeer) {
	if !m.stopped {
		m.stopped = true
		close(m.done)
	}
}
func (s *Service) mediaOwner(profile accounts.Profile, token, id string) *peer {
	p := s.peers[profile.CIDN]
	c := s.calls[id]
	if s.closed || p == nil || p.stopped || p.virtual || p.profile.AccountID != profile.AccountID ||
		p.sessionTag != tokenTag(token) || c == nil || p.callID != id ||
		(c.caller != p && c.callee != p) || (c.state != "accepted" && c.state != "connected") {
		return nil
	}
	return p
}
func (s *Service) serveMediaHTTP(w http.ResponseWriter, r *http.Request) {
	profile, token, ok := s.authorizeSocket(w, r, MediaSubprotocol)
	if !ok {
		return
	}
	id := r.PathValue("call_id")
	if !validUUID(id) {
		httpError(w, 404, "not_found")
		return
	}
	s.mu.Lock()
	p := s.mediaOwner(profile, token, id)
	allowed := p != nil && p.media == nil
	s.mu.Unlock()
	if !allowed {
		httpError(w, 404, "not_found")
		return
	}
	conn := acceptSocket(w, r, MediaSubprotocol)
	if conn == nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(mediaBytes)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	s.mu.Lock()
	p = s.mediaOwner(profile, token, id)
	var m *mediaPeer
	if p != nil && p.media == nil {
		m = &mediaPeer{owner: p, callID: id, out: make(chan []byte, 6), done: make(chan struct{}), lastPacket: time.Now()}
		p.media = m
		c := s.calls[id]
		if c.caller.media != nil && c.callee.media != nil {
			if c.state != "connected" {
				c.deadline = time.Now().Add(4 * time.Hour)
			}
			c.state = "connected"
			c.resumeUntil = time.Time{}
			c.version++
			s.notify(c)
		}
	}
	s.mu.Unlock()
	if m == nil {
		return
	}
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if p.media == m {
			p.media = nil
			if c := s.calls[id]; c != nil && c.state != "ended" {
				if c.state == "connected" && !m.terminal {
					s.interruptMedia(c, time.Now())
				} else {
					s.end(c, "disconnected", time.Now())
				}
			}
		}
		stopMedia(m)
	}()
	written := make(chan struct{})
	go func() { defer close(written); defer cancel(); defer conn.CloseNow(); s.writeMedia(ctx, conn, m, token) }()
	defer func() { cancel(); _ = conn.CloseNow(); <-written }()
	window, frames := time.Now(), 0
	for {
		kind, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if time.Since(window) >= time.Second {
			window, frames = time.Now(), 0
		}
		frames++
		if kind != websocket.MessageBinary || !validMediaPacket(raw) || frames > 100 {
			s.mu.Lock()
			m.terminal = true
			s.mu.Unlock()
			return
		}
		if !s.forwardMedia(m, raw, time.Now()) {
			return
		}
	}
}
func validMediaPacket(raw []byte) bool {
	return len(raw) == mediaBytes && raw[0] == 0x80 && raw[1]&0x7f == 0 && binary.BigEndian.Uint32(raw[8:12]) != 0
}
func (s *Service) forwardMedia(m *mediaPeer, raw []byte, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire(now)
	p := m.owner
	c := s.calls[m.callID]
	if m.stopped || p.stopped || p.media != m || s.peers[p.profile.CIDN] != p || c == nil || c.state == "ended" {
		return false
	}
	seq, stamp, ssrc := binary.BigEndian.Uint16(raw[2:4]), binary.BigEndian.Uint32(raw[4:8]), binary.BigEndian.Uint32(raw[8:12])
	if m.initialized {
		delta := uint16(seq - m.sequence)
		if delta == 0 || delta >= 32768 || ssrc != m.ssrc || stamp != m.timestamp+uint32(delta)*160 {
			m.terminal = true
			return false
		}
	}
	m.initialized = true
	m.sequence = seq
	m.timestamp = stamp
	m.ssrc = ssrc
	m.lastPacket = now
	if c.state != "connected" || !c.resumeUntil.IsZero() {
		return true
	}
	other := c.caller
	if other == p {
		other = c.callee
	}
	if other.media == nil || other.media.stopped {
		return false
	}
	out := other.media.out
	select {
	case out <- raw:
	default:
		select {
		case <-out:
		default:
		}
		select {
		case out <- raw:
		default:
		}
	}
	return true
}
func (s *Service) writeMedia(ctx context.Context, conn *websocket.Conn, m *mediaPeer, token string) {
	write := func(kind websocket.MessageType, raw []byte) bool {
		w, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return conn.Write(w, kind, raw) == nil
	}
	if !write(websocket.MessageText, []byte(`{"type":"ready"}`)) {
		return
	}
	validate := time.NewTicker(2 * time.Second)
	defer validate.Stop()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.done:
			return
		case packet := <-m.out:
			if !write(websocket.MessageBinary, packet) {
				return
			}
		case <-validate.C:
			if _, err := s.authenticate(ctx, token); err != nil {
				s.mu.Lock()
				m.terminal = true
				s.mu.Unlock()
				return
			}
			s.mu.Lock()
			expired := time.Since(m.lastPacket) > 5*time.Second
			s.mu.Unlock()
			if expired {
				return
			}
		case <-ping.C:
			p, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := conn.Ping(p)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
