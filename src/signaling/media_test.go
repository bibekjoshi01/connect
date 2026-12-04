package signaling

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"strings"
	"testing"
	"time"

	"connect.local/api/src/accounts"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

func mediaPacket(seq uint16, stamp, ssrc uint32) []byte {
	p := make([]byte, mediaBytes)
	p[0] = 0x80
	binary.BigEndian.PutUint16(p[2:4], seq)
	binary.BigEndian.PutUint32(p[4:8], stamp)
	binary.BigEndian.PutUint32(p[8:12], ssrc)
	for i := 12; i < len(p); i++ {
		p[i] = 0xff
	}
	return p
}
func acceptedCall(t *testing.T) (*fixture, *websocket.Conn, *websocket.Conn, string, string, string) {
	t.Helper()
	f := newFixture(t)
	ta, tb := f.credential("0123456789"), f.credential("9876543210")
	a, b := f.connect(t, ta), f.connect(t, tb)
	r := send(t, a, "invite", "9876543210")
	c := wantCall(t, a, "ringing", "outgoing", "9876543210")
	wantCall(t, b, "ringing", "incoming", "0123456789")
	wantAck(t, a, r, c.ID)
	r = send(t, b, "accept", c.ID)
	wantCall(t, a, "accepted", "outgoing", "9876543210")
	wantCall(t, b, "accepted", "incoming", "0123456789")
	wantAck(t, b, r, c.ID)
	return f, a, b, ta, tb, c.ID
}
func openMedia(t *testing.T, f *fixture, token, id string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, strings.Replace(f.server.URL, "https://", "wss://", 1)+"/v1/calls/"+id+"/media", &websocket.DialOptions{HTTPClient: f.server.Client(), HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}, Subprotocols: []string{MediaSubprotocol}})
	if err != nil {
		t.Fatalf("open test media: %v", err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	if e := read(t, c); e.Type != "ready" {
		t.Fatal("media not ready")
	}
	return c
}
func writePacket(t *testing.T, c *websocket.Conn, packet []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if c.Write(ctx, websocket.MessageBinary, packet) != nil {
		t.Fatal("write test media")
	}
}
func readPacket(t *testing.T, c *websocket.Conn, want []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	kind, raw, err := c.Read(ctx)
	if err != nil || kind != websocket.MessageBinary || !bytes.Equal(raw, want) {
		t.Fatal("media packet not relayed exactly")
	}
}
func TestVoiceRelayBothDirectionsAndHangup(t *testing.T) {
	f, a, b, ta, tb, id := acceptedCall(t)
	ma := openMedia(t, f, ta, id)
	writePacket(t, ma, mediaPacket(500, 5550, 1))
	mb := openMedia(t, f, tb, id)
	wantCall(t, a, "connected", "outgoing", "9876543210")
	wantCall(t, b, "connected", "incoming", "0123456789")
	p := mediaPacket(501, 5710, 1)
	writePacket(t, ma, p)
	readPacket(t, mb, p)
	p = mediaPacket(65535, 0xffffff60, 2)
	writePacket(t, mb, p)
	readPacket(t, ma, p)
	p = mediaPacket(0, 0, 2)
	writePacket(t, mb, p)
	readPacket(t, ma, p)
	r := send(t, a, "hangup", id)
	wantCall(t, a, "ended", "outgoing", "9876543210")
	wantCall(t, b, "ended", "incoming", "0123456789")
	wantAck(t, a, r, id)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, _, err := mb.Read(ctx); err == nil {
		t.Fatal("media outlived hangup")
	}
}
func TestVoiceRelayRejectsForeignStaleAndDuplicateAttachments(t *testing.T) {
	f, _, _, ta, tb, id := acceptedCall(t)
	_ = openMedia(t, f, ta, id)
	stale := accounts.RandomValue()
	f.mu.Lock()
	f.profiles[stale] = f.profiles[tb]
	f.mu.Unlock()
	for _, tc := range []struct{ token, id string }{{ta, id}, {stale, id}, {f.credential("1234567890"), id}, {tb, uuid.NewString()}} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		c, res, err := websocket.Dial(ctx, strings.Replace(f.server.URL, "https://", "wss://", 1)+"/v1/calls/"+tc.id+"/media", &websocket.DialOptions{HTTPClient: f.server.Client(), HTTPHeader: http.Header{"Authorization": {"Bearer " + tc.token}}, Subprotocols: []string{MediaSubprotocol}})
		cancel()
		if c != nil {
			_ = c.CloseNow()
		}
		if err == nil || res == nil || res.StatusCode != 404 {
			t.Fatal("unrelated/stale/duplicate media admitted")
		}
	}
}
func TestVoiceRelayMalformedReplayAndSSRCChangesEndCall(t *testing.T) {
	for _, kind := range []string{"short", "payload", "replay", "timestamp", "ssrc"} {
		t.Run(kind, func(t *testing.T) {
			f, a, b, ta, tb, id := acceptedCall(t)
			ma, mb := openMedia(t, f, ta, id), openMedia(t, f, tb, id)
			wantCall(t, a, "connected", "outgoing", "9876543210")
			wantCall(t, b, "connected", "incoming", "0123456789")
			p := mediaPacket(1, 160, 1)
			writePacket(t, ma, p)
			readPacket(t, mb, p)
			switch kind {
			case "short":
				p = p[:20]
			case "payload":
				p[1] = 8
			case "timestamp":
				p = mediaPacket(2, 999, 1)
			case "ssrc":
				p = mediaPacket(2, 320, 2)
			}
			writePacket(t, ma, p)
			ended := wantCall(t, b, "ended", "incoming", "0123456789")
			if ended.Reason != "disconnected" {
				t.Fatal("invalid media not disconnected")
			}
		})
	}
}
func TestVoiceQueueDropsOldestAndRejectsBackwardPackets(t *testing.T) {
	s := New(nil, false)
	defer s.Close()
	now := time.Now()
	a, _ := s.join(accounts.Profile{CIDN: "0123456789"}, now)
	b, _ := s.join(accounts.Profile{CIDN: "9876543210"}, now)
	id := uuid.NewString()
	a.callID, b.callID = id, id
	s.calls[id] = &call{id: id, caller: a, callee: b, state: "connected", deadline: now.Add(time.Hour)}
	a.media = &mediaPeer{owner: a, callID: id, out: make(chan []byte, 6), done: make(chan struct{})}
	b.media = &mediaPeer{owner: b, callID: id, out: make(chan []byte, 6), done: make(chan struct{})}
	for i := range 20 {
		if !s.forwardMedia(a.media, mediaPacket(uint16(i), uint32(i*160), 1), now) {
			t.Fatal("valid queue input rejected")
		}
	}
	if len(b.media.out) != 6 {
		t.Fatal("unbounded media queue")
	}
	if p := <-b.media.out; binary.BigEndian.Uint16(p[2:4]) != 14 {
		t.Fatal("stale queue data retained")
	}
	if s.forwardMedia(a.media, mediaPacket(18, 18*160, 1), now) {
		t.Fatal("backward replay allowed")
	}
}
