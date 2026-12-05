package signaling

import (
	"testing"
	"time"

	"connect.local/api/src/accounts"
	"github.com/google/uuid"
)

func TestEstablishedCallResumptionIsBoundToSessionAndDeadline(t *testing.T) {
	for _, same := range []bool{true, false} {
		t.Run(map[bool]string{true: "same_session", false: "replacement_session"}[same], func(t *testing.T) {
			s := New(nil, false)
			defer s.Close()
			now := time.Now()
			profile := accounts.Profile{AccountID: uuid.NewString(), CIDN: "0123456789", Username: "alice"}
			tag := tokenTag(accounts.RandomValue())
			a, _ := s.joinAuthenticated(profile, tag, now)
			<-a.out
			b, _ := s.join(accounts.Profile{CIDN: "9876543210", Username: "bob"}, now)
			<-b.out
			s.command(a, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: b.profile.CIDN}, now)
			c := s.calls[a.callID]
			c.state = "connected"
			originalDeadline := now.Add(time.Hour)
			c.deadline = originalDeadline
			a.media = &mediaPeer{owner: a, callID: c.id, out: make(chan []byte, 6), done: make(chan struct{})}
			b.media = &mediaPeer{owner: b, callID: c.id, out: make(chan []byte, 6), done: make(chan struct{})}
			oldMedia := a.media
			s.leave(a)
			if c.state != "connected" || c.resumeUntil.IsZero() || !oldMedia.stopped || b.media != nil {
				t.Fatal("outage did not suspend media in a bounded window")
			}
			until := c.resumeUntil
			s.mu.Lock()
			s.interruptMedia(c, now.Add(time.Second))
			s.mu.Unlock()
			if c.resumeUntil != until {
				t.Fatal("repeated outage extended grace window")
			}
			if !same {
				tag = tokenTag(accounts.RandomValue())
			}
			replacement, _ := s.joinAuthenticated(profile, tag, now.Add(2*time.Second))
			<-replacement.out
			s.leave(a) // stale handler cleanup must not terminate the replacement call.
			if same {
				event := <-replacement.out
				if event.Call == nil || event.Call.ID != c.id || replacement.callID != c.id || c.caller != replacement || c.state != "connected" {
					t.Fatal("same session did not restore established call")
				}
				if !c.deadline.Equal(originalDeadline) {
					t.Fatal("resumption extended call lifetime")
				}
				s.mu.Lock()
				s.expire(until)
				s.mu.Unlock()
				if c.state != "ended" || c.reason != "disconnected" {
					t.Fatal("outage deadline was not terminal")
				}
			} else if c.state != "ended" || replacement.callID != "" {
				t.Fatal("new session inherited old call")
			}
		})
	}
}

func TestMediaReconnectStartsFreshRTPAndPreservesCall(t *testing.T) {
	f, a, b, ta, tb, id := acceptedCall(t)
	first := openMedia(t, f, ta, id)
	_ = openMedia(t, f, tb, id)
	wantCall(t, a, "connected", "outgoing", "9876543210")
	wantCall(t, b, "connected", "incoming", "0123456789")
	writePacket(t, first, mediaPacket(900, 144000, 1))
	_ = first.CloseNow()
	wantCall(t, a, "connected", "outgoing", "9876543210")
	wantCall(t, b, "connected", "incoming", "0123456789")
	f.s.mu.Lock()
	oldDeadline := f.s.calls[id].deadline
	f.s.mu.Unlock()
	ma := openMedia(t, f, ta, id)
	mb := openMedia(t, f, tb, id)
	wantCall(t, a, "connected", "outgoing", "9876543210")
	wantCall(t, b, "connected", "incoming", "0123456789")
	packet := mediaPacket(1, 160, 99)
	writePacket(t, ma, packet)
	readPacket(t, mb, packet)
	f.s.mu.Lock()
	resumed := f.s.calls[id].resumeUntil.IsZero() && f.s.calls[id].deadline.Equal(oldDeadline)
	f.s.mu.Unlock()
	if !resumed {
		t.Fatal("media did not restore bounded call")
	}
	request := send(t, b, "hangup", id)
	wantCall(t, a, "ended", "outgoing", "9876543210")
	wantCall(t, b, "ended", "incoming", "0123456789")
	wantAck(t, b, request, id)
}

func TestRevocationEndsEstablishedCallWithoutResumeWindow(t *testing.T) {
	f, a, b, ta, tb, id := acceptedCall(t)
	_ = openMedia(t, f, ta, id)
	_ = openMedia(t, f, tb, id)
	wantCall(t, a, "connected", "outgoing", "9876543210")
	wantCall(t, b, "connected", "incoming", "0123456789")
	f.mu.Lock()
	delete(f.profiles, ta)
	f.mu.Unlock()
	ended := wantCall(t, b, "ended", "incoming", "0123456789")
	if ended.Reason != "disconnected" {
		t.Fatal("revocation did not fail closed")
	}
	f.s.mu.Lock()
	grace := f.s.calls[id].resumeUntil
	f.s.mu.Unlock()
	if !grace.IsZero() {
		t.Fatal("revoked session was offered resumption")
	}
}
