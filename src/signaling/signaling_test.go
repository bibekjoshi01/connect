package signaling

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connect.local/api/src/accounts"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
)

type fixture struct {
	s        *Service
	server   *httptest.Server
	mu       sync.Mutex
	profiles map[string]accounts.Profile
	ctx      context.Context
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	f := &fixture{ctx: ctx, profiles: make(map[string]accounts.Profile)}
	f.s = New(func(ctx context.Context, token string) (accounts.Profile, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		p, ok := f.profiles[token]
		if !ok {
			return accounts.Profile{}, accounts.ErrUnauthorized
		}
		return p, nil
	}, false)
	mux := http.NewServeMux()
	f.s.RegisterRoutes(mux)
	f.server = httptest.NewUnstartedServer(mux)
	// Existing API HTTP deadlines must not kill an upgraded connection.
	f.server.Config.ReadTimeout = 100 * time.Millisecond
	f.server.Config.WriteTimeout = 100 * time.Millisecond
	f.server.StartTLS()
	done := make(chan struct{})
	go func() { defer close(done); f.s.Run(ctx) }()
	t.Cleanup(func() { cancel(); f.s.Close(); <-done; f.server.Close() })
	return f
}
func (f *fixture) credential(cidn string) string {
	token := accounts.RandomValue()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.profiles[token] = accounts.Profile{AccountID: uuid.NewString(), CIDN: cidn, Username: "user_" + cidn}
	return token
}
func (f *fixture) connect(t *testing.T, token string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 3*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, strings.Replace(f.server.URL, "https://", "wss://", 1)+"/v1/signaling", &websocket.DialOptions{HTTPClient: f.server.Client(), HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}, Subprotocols: []string{Subprotocol}})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	if got := read(t, c); got.Type != "ready" {
		t.Fatalf("want ready, got %s", got.Type)
	}
	return c
}
func read(t *testing.T, c *websocket.Conn) Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var v Event
	if err := wsjson.Read(ctx, c, &v); err != nil {
		t.Fatalf("read: %v", err)
	}
	return v
}
func send(t *testing.T, c *websocket.Conn, kind, target string) string {
	t.Helper()
	cmd := Command{Type: kind, RequestID: uuid.NewString()}
	if kind == "invite" {
		cmd.ToCIDN = target
	} else {
		cmd.CallID = target
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c, cmd); err != nil {
		t.Fatalf("send: %v", err)
	}
	return cmd.RequestID
}
func wantCall(t *testing.T, c *websocket.Conn, state, direction, peerCIDN string) Snapshot {
	t.Helper()
	event := read(t, c)
	if event.Type != "call" || event.Call == nil {
		t.Fatalf("want call %s, got %+v", state, event)
	}
	v := *event.Call
	if v.State != state || v.Direction != direction || v.Peer.CIDN != peerCIDN {
		t.Fatalf("unexpected call: %+v", v)
	}
	return v
}
func wantAck(t *testing.T, c *websocket.Conn, requestID, callID string) {
	t.Helper()
	e := read(t, c)
	if e.Type != "ack" || e.RequestID != requestID || e.CallID != callID {
		t.Fatalf("unexpected ack: %+v", e)
	}
}
func wantError(t *testing.T, c *websocket.Conn, code string) {
	t.Helper()
	e := read(t, c)
	if e.Type != "error" || e.Error != code {
		t.Fatalf("want error %s, got %+v", code, e)
	}
}
func TestActualWebSocketCallLifecycle(t *testing.T) {
	f := newFixture(t)
	a := f.connect(t, f.credential("0123456789"))
	b := f.connect(t, f.credential("9876543210"))
	c := f.connect(t, f.credential("1234567890"))
	// Outlive the ordinary HTTP deadlines, then prove both directions still work.
	time.Sleep(250 * time.Millisecond)
	invite := send(t, a, "invite", "9876543210")
	out := wantCall(t, a, "ringing", "outgoing", "9876543210")
	in := wantCall(t, b, "ringing", "incoming", "0123456789")
	if out.ID != in.ID || out.Version != 1 || !out.DeadlineAt.Equal(in.DeadlineAt) {
		t.Fatal("participants disagree")
	}
	wantAck(t, a, invite, out.ID)
	send(t, c, "invite", "9876543210")
	wantError(t, c, "busy")
	send(t, c, "accept", out.ID)
	wantError(t, c, "not_found")
	send(t, a, "accept", out.ID)
	wantError(t, a, "conflict")
	send(t, a, "reject", out.ID)
	wantError(t, a, "conflict")
	accept := send(t, b, "accept", out.ID)
	accepted := wantCall(t, a, "accepted", "outgoing", "9876543210")
	wantCall(t, b, "accepted", "incoming", "0123456789")
	if accepted.Version != 2 {
		t.Fatal("version did not advance")
	}
	wantAck(t, b, accept, out.ID)
	send(t, a, "cancel", out.ID)
	wantError(t, a, "conflict")
	hangup := send(t, b, "hangup", out.ID)
	ended := wantCall(t, a, "ended", "outgoing", "9876543210")
	wantCall(t, b, "ended", "incoming", "0123456789")
	if ended.Reason != "hangup" || ended.Version != 3 {
		t.Fatal("incorrect termination")
	}
	wantAck(t, b, hangup, out.ID)
	again := send(t, b, "hangup", out.ID)
	wantCall(t, b, "ended", "incoming", "0123456789")
	wantAck(t, b, again, out.ID)
	// Terminal snapshots did not leave either account busy; reverse the caller.
	send(t, b, "invite", "0123456789")
	wantCall(t, a, "ringing", "incoming", "9876543210")
	wantCall(t, b, "ringing", "outgoing", "0123456789")
}
func TestRejectCancelAndDisconnect(t *testing.T) {
	for _, action := range []string{"reject", "cancel", "disconnect"} {
		t.Run(action, func(t *testing.T) {
			f := newFixture(t)
			a := f.connect(t, f.credential("0123456789"))
			b := f.connect(t, f.credential("9876543210"))
			r := send(t, a, "invite", "9876543210")
			v := wantCall(t, a, "ringing", "outgoing", "9876543210")
			wantCall(t, b, "ringing", "incoming", "0123456789")
			wantAck(t, a, r, v.ID)
			switch action {
			case "reject":
				send(t, b, "reject", v.ID)
			case "cancel":
				send(t, a, "cancel", v.ID)
			case "disconnect":
				_ = b.CloseNow()
			}
			got := wantCall(t, a, "ended", "outgoing", "9876543210")
			want := map[string]string{"reject": "rejected", "cancel": "cancelled", "disconnect": "disconnected"}[action]
			if got.Reason != want {
				t.Fatalf("want %s, got %s", want, got.Reason)
			}
		})
	}
}
func TestRevocationClosesSocketAndEndsCall(t *testing.T) {
	f := newFixture(t)
	a := f.connect(t, f.credential("0123456789"))
	token := f.credential("9876543210")
	b := f.connect(t, token)
	r := send(t, a, "invite", "9876543210")
	v := wantCall(t, a, "ringing", "outgoing", "9876543210")
	wantCall(t, b, "ringing", "incoming", "0123456789")
	wantAck(t, a, r, v.ID)
	f.mu.Lock()
	delete(f.profiles, token)
	f.mu.Unlock()
	got := wantCall(t, a, "ended", "outgoing", "9876543210")
	if got.Reason != "disconnected" {
		t.Fatal("revocation did not disconnect")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, _, err := b.Read(ctx); err == nil {
		t.Fatal("revoked connection still usable")
	}
}
func TestReplacementAndQuotasSurviveReconnect(t *testing.T) {
	f := newFixture(t)
	token := f.credential("0123456789")
	a := f.connect(t, token)
	for range 6 {
		send(t, a, "invite", "9876543210")
		wantError(t, a, "unavailable")
	}
	b := f.connect(t, token)
	send(t, b, "invite", "9876543210")
	wantError(t, b, "rate_limited")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, _, err := a.Read(ctx); err == nil {
		t.Fatal("old connection survived replacement")
	}
}
func TestHandshakeRejectsUnauthorizedQueriesOriginsAndProtocols(t *testing.T) {
	f := newFixture(t)
	token := f.credential("0123456789")
	for _, tc := range []struct {
		name, suffix, token, origin string
		protocols                   []string
		status                      int
	}{
		{"missing token", "", "", "", []string{Subprotocol}, 401},
		{"unknown token", "", accounts.RandomValue(), "", []string{Subprotocol}, 401},
		{"query token", "?token=never-put-secrets-in-urls", token, "", []string{Subprotocol}, 400},
		{"browser origin", "", token, "https://example.com", []string{Subprotocol}, 400},
		{"missing protocol", "", token, "", nil, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := http.Header{}
			if tc.token != "" {
				headers.Set("Authorization", "Bearer "+tc.token)
			}
			if tc.origin != "" {
				headers.Set("Origin", tc.origin)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			conn, res, err := websocket.Dial(ctx, strings.Replace(f.server.URL, "https://", "wss://", 1)+"/v1/signaling"+tc.suffix, &websocket.DialOptions{HTTPClient: f.server.Client(), HTTPHeader: headers, Subprotocols: tc.protocols})
			if conn != nil {
				_ = conn.CloseNow()
			}
			if err == nil || res == nil || res.StatusCode != tc.status {
				t.Fatalf("unexpected handshake result: %v", err)
			}
		})
	}
}
func TestDecodeStrictEnvelope(t *testing.T) {
	r := uuid.NewString()
	id := uuid.NewString()
	valid := fmt.Sprintf(`{"type":"accept","request_id":%q,"call_id":%q}`, r, id)
	if _, err := decode([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		valid + `{}`, strings.Replace(valid, `"accept"`, `null`, 1), strings.Replace(valid, `"accept"`, `[]`, 1),
		strings.Replace(valid, `"call_id":`, `"type":"invite","call_id":`, 1),
		strings.Replace(valid, `"call_id"`, `"unknown"`, 1), strings.Replace(valid, r, "bad-id", 1),
		strings.Replace(valid, `"accept"`, `"arbitrary"`, 1), `[]`, strings.Repeat(" ", 1025),
	} {
		if _, err := decode([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid envelope: %q", raw)
		}
	}
}
func TestMalformedFramesCloseConnection(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind websocket.MessageType
		raw  []byte
	}{
		{"duplicates", websocket.MessageText, []byte(`{"type":"invite","type":"accept"}`)},
		{"binary", websocket.MessageBinary, []byte(`{}`)},
		{"oversize", websocket.MessageText, []byte(strings.Repeat("x", 1025))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			c := f.connect(t, f.credential("0123456789"))
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := c.Write(ctx, tc.kind, tc.raw); err != nil {
				t.Fatal(err)
			}
			if _, _, err := c.Read(ctx); err == nil {
				t.Fatal("malformed connection survived")
			}
		})
	}
}
func TestDeadlinesAndParticipantAuthority(t *testing.T) {
	s := New(nil, false)
	defer s.Close()
	now := time.Now()
	a, _ := s.join(accounts.Profile{AccountID: "a", CIDN: "0123456789"}, now)
	b, _ := s.join(accounts.Profile{AccountID: "b", CIDN: "9876543210"}, now)
	<-a.out
	<-b.out
	s.command(a, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: b.profile.CIDN}, now)
	id := (<-a.out).Call.ID
	<-a.out
	<-b.out
	// The accept itself enforces expiry; no dependency on cleanup scheduling.
	s.command(b, Command{Type: "accept", RequestID: uuid.NewString(), CallID: id}, now.Add(ringTimeout))
	if e := <-a.out; e.Call == nil || e.Call.Reason != "no_answer" {
		t.Fatal("late accept resurrected call")
	}
	<-b.out
	if e := <-b.out; e.Error != "conflict" {
		t.Fatal("late accept succeeded")
	}
	// An old connection's cleanup must not erase its replacement's presence.
	replacement, _ := s.join(a.profile, now.Add(time.Second))
	s.leave(a)
	if s.peers[a.profile.CIDN] != replacement {
		t.Fatal("old cleanup removed replacement")
	}
}
func TestSetupDeadlineAndBoundedQueues(t *testing.T) {
	s := New(nil, false)
	defer s.Close()
	now := time.Now()
	a, _ := s.join(accounts.Profile{AccountID: "a", CIDN: "0123456789"}, now)
	b, _ := s.join(accounts.Profile{AccountID: "b", CIDN: "9876543210"}, now)
	<-a.out
	<-b.out
	s.command(a, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: b.profile.CIDN}, now)
	id := (<-a.out).Call.ID
	<-a.out
	<-b.out
	s.command(b, Command{Type: "accept", RequestID: uuid.NewString(), CallID: id}, now)
	<-a.out
	<-b.out
	<-b.out
	s.mu.Lock()
	s.expire(now.Add(setupTimeout))
	s.mu.Unlock()
	if e := <-a.out; e.Call == nil || e.Call.Reason != "setup_timeout" {
		t.Fatal("accepted call has no setup bound")
	}
	for range 40 {
		s.mu.Lock()
		emit(a, Event{Type: "ready"})
		s.mu.Unlock()
	}
	select {
	case <-a.done:
	default:
		t.Fatal("slow reader was not disconnected")
	}
	if len(a.out) > 32 {
		t.Fatal("unbounded queue")
	}
	s.mu.Lock()
	s.expire(now.Add(setupTimeout + retainEnded))
	s.mu.Unlock()
	if len(s.calls) != 0 {
		t.Fatal("terminal records not collected")
	}
}
func TestConcurrentCrossInvitesCreateOneCall(t *testing.T) {
	s := New(nil, false)
	defer s.Close()
	now := time.Now()
	a, _ := s.join(accounts.Profile{CIDN: "0123456789"}, now)
	b, _ := s.join(accounts.Profile{CIDN: "9876543210"}, now)
	var wg sync.WaitGroup
	for _, pair := range [][2]*peer{{a, b}, {b, a}} {
		wg.Add(1)
		go func(p, q *peer) {
			defer wg.Done()
			s.command(p, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: q.profile.CIDN}, now)
		}(pair[0], pair[1])
	}
	wg.Wait()
	if len(s.calls) != 1 || a.callID != b.callID || a.callID == "" {
		t.Fatal("cross invites created inconsistent calls")
	}
}
func TestSnapshotDoesNotLeakAccountID(t *testing.T) {
	v, _ := json.Marshal(Event{Type: "call", Call: &Snapshot{Peer: Identity{CIDN: "0123456789", Username: "alice"}}})
	if strings.Contains(string(v), "account_id") {
		t.Fatal("internal identity exposed")
	}
}

func TestTransportPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, remote string
		development  bool
		secure       bool
		want         int
	}{
		{"development loopback", "127.0.0.1:12", true, false, 401},
		{"development remote", "203.0.113.2:12", true, false, 400},
		{"production loopback", "127.0.0.1:12", false, false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(nil, tc.development)
			r := httptest.NewRequest("GET", "http://localhost/v1/signaling", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Forwarded-Proto", "https")
			w := httptest.NewRecorder()
			s.serveHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}
func TestInvalidCIDNsAndLimits(t *testing.T) {
	s := New(nil, false)
	defer s.Close()
	now := time.Now()
	a, _ := s.join(accounts.Profile{CIDN: "0123456789"}, now)
	<-a.out
	for _, target := range []string{"0000000000", "1111111111", "0123456789", "123", "abcdefghij"} {
		s.command(a, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: target}, now)
		if e := <-a.out; e.Error != "invalid_request" {
			t.Fatal("invalid CIDN accepted")
		}
	}
	for range 55 {
		s.command(a, Command{Type: "hangup", RequestID: uuid.NewString(), CallID: uuid.NewString()}, now)
		<-a.out
	}
	s.command(a, Command{Type: "hangup", RequestID: uuid.NewString(), CallID: uuid.NewString()}, now)
	if e := <-a.out; e.Error != "rate_limited" {
		t.Fatal("command quota not enforced")
	}
	for range 9 {
		if _, err := s.join(a.profile, now); err != "" {
			t.Fatal("early connection limit")
		}
	}
	if _, err := s.join(a.profile, now); err != "rate_limited" {
		t.Fatal("connection quota not enforced")
	}
	if _, err := s.join(a.profile, now.Add(time.Minute)); err != "" {
		t.Fatal("connection quota did not reset")
	}
}
func TestBoundedPresenceAndCallRecords(t *testing.T) {
	s := New(nil, false)
	defer s.Close()
	now := time.Now()
	for i := range maxPeers {
		_, err := s.join(accounts.Profile{CIDN: fmt.Sprintf("%010d", i+1)}, now)
		if err != "" {
			t.Fatal("early presence bound")
		}
	}
	if _, err := s.join(accounts.Profile{CIDN: "9876543210"}, now); err != "unavailable" {
		t.Fatal("presence unbounded")
	}
	// A replacement is allowed at capacity, without increasing the peer count.
	if _, err := s.join(accounts.Profile{CIDN: "0000000001"}, now); err != "" || len(s.peers) != maxPeers {
		t.Fatal("replacement consumed another presence slot")
	}
	a, b := s.peers["0000000001"], s.peers["0000000002"]
	<-a.out
	<-b.out
	for range maxCalls {
		id := uuid.NewString()
		s.calls[id] = &call{id: id, state: "ended", deadline: now.Add(time.Minute)}
	}
	s.command(a, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: b.profile.CIDN}, now)
	if e := <-a.out; e.Error != "unavailable" {
		t.Fatal("retained calls unbounded")
	}
	if len(s.calls) != maxCalls {
		t.Fatal("call capacity changed")
	}
}
func TestShutdownClosesConnections(t *testing.T) {
	f := newFixture(t)
	c := f.connect(t, f.credential("0123456789"))
	f.s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, _, err := c.Read(ctx); err == nil {
		t.Fatal("socket survived server shutdown")
	}
}
