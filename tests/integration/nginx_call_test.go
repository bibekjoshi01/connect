//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"connect.local/api/src/accounts"
	"connect.local/api/src/signaling"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
)

func testProxiedCall(t *testing.T, client *http.Client, base string, caller accounts.Session) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"username": "nginx_peer", "password": "a private proxy integration phrase"})
	response, err := client.Post(base+"/v1/accounts", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal("create synthetic Nginx call peer")
	}
	var callee accounts.Session
	err = json.NewDecoder(response.Body).Decode(&callee)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != 201 {
		t.Fatal("invalid synthetic Nginx call peer")
	}
	wsbase := strings.Replace(base, "https://", "wss://", 1)
	connect := func(token, path, protocol string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, wsbase+path, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}, Subprotocols: []string{protocol}})
		if err != nil {
			t.Fatal("Nginx WebSocket upgrade failed")
		}
		t.Cleanup(func() { _ = conn.CloseNow() })
		var ready struct {
			Type string `json:"type"`
		}
		if wsjson.Read(ctx, conn, &ready) != nil || ready.Type != "ready" {
			t.Fatal("Nginx WebSocket missing ready")
		}
		return conn
	}
	read := func(conn *websocket.Conn, kind, state string) signaling.Event {
		t.Helper()
		var event signaling.Event
		if wsjson.Read(ctx, conn, &event) != nil || event.Type != kind || (state != "" && (event.Call == nil || event.Call.State != state)) {
			t.Fatal("Nginx call event did not match expected state")
		}
		return event
	}
	send := func(conn *websocket.Conn, kind, target string) {
		t.Helper()
		cmd := signaling.Command{Type: kind, RequestID: uuid.NewString()}
		if kind == "invite" {
			cmd.ToCIDN = target
		} else {
			cmd.CallID = target
		}
		if wsjson.Write(ctx, conn, cmd) != nil {
			t.Fatal("Nginx call command failed")
		}
	}
	a := connect(caller.Token, "/v1/signaling", signaling.Subprotocol)
	b := connect(callee.Token, "/v1/signaling", signaling.Subprotocol)
	send(a, "invite", callee.Profile.CIDN)
	call := read(a, "call", "ringing").Call.ID
	read(a, "ack", "")
	read(b, "call", "ringing")
	send(b, "accept", call)
	read(a, "call", "accepted")
	read(b, "call", "accepted")
	read(b, "ack", "")
	ma := connect(caller.Token, "/v1/calls/"+call+"/media", signaling.MediaSubprotocol)
	mb := connect(callee.Token, "/v1/calls/"+call+"/media", signaling.MediaSubprotocol)
	read(a, "call", "connected")
	read(b, "call", "connected")
	packet := make([]byte, 172)
	packet[0] = 0x80
	packet[11] = 1
	for i := 12; i < len(packet); i++ {
		packet[i] = 0xff
	}
	if ma.Write(ctx, websocket.MessageBinary, packet) != nil {
		t.Fatal("send media through Nginx")
	}
	kind, actual, err := mb.Read(ctx)
	if err != nil || kind != websocket.MessageBinary || !bytes.Equal(actual, packet) {
		t.Fatal("Nginx media was not relayed")
	}
	send(a, "hangup", call)
	read(a, "call", "ended")
	read(b, "call", "ended")
	read(a, "ack", "")
}
