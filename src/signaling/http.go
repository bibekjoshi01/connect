package signaling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"connect.local/api/src/accounts"
	"connect.local/api/src/transport"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/v1/signaling", s.serveHTTP)
	mux.HandleFunc("/v1/calls/{call_id}/media", s.serveMediaHTTP)
}
func httpError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
func (s *Service) authenticate(ctx context.Context, token string) (accounts.Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, accounts.OperationTimeout)
	defer cancel()
	return s.auth(ctx, token)
}
func (s *Service) authorizeSocket(w http.ResponseWriter, r *http.Request, protocol string) (accounts.Profile, string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !transport.IsHTTPS(r) && !(s.development && net.ParseIP(host).IsLoopback()) {
		httpError(w, 400, "https_required")
		return accounts.Profile{}, "", false
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpError(w, 405, "invalid_request")
		return accounts.Profile{}, "", false
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 || len(r.TransferEncoding) != 0 || len(r.Header.Values("Origin")) != 0 {
		httpError(w, 400, "invalid_request")
		return accounts.Profile{}, "", false
	}
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		httpError(w, 401, "unauthorized")
		return accounts.Profile{}, "", false
	}
	parts := strings.Split(values[0], " ")
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		httpError(w, 401, "unauthorized")
		return accounts.Profile{}, "", false
	}
	if _, err := accounts.DecodeValue(parts[1]); err != nil {
		httpError(w, 401, "unauthorized")
		return accounts.Profile{}, "", false
	}
	profile, err := s.authenticate(r.Context(), parts[1])
	if err != nil {
		if errors.Is(err, accounts.ErrUnauthorized) {
			httpError(w, 401, "unauthorized")
		} else {
			httpError(w, 503, "unavailable")
		}
		return accounts.Profile{}, "", false
	}
	protocols := r.Header.Values("Sec-WebSocket-Protocol")
	if len(protocols) != 1 || strings.TrimSpace(protocols[0]) != protocol {
		httpError(w, 400, "invalid_request")
		return accounts.Profile{}, "", false
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		httpError(w, 400, "invalid_request")
		return accounts.Profile{}, "", false
	}
	return profile, parts[1], true
}

func acceptSocket(w http.ResponseWriter, r *http.Request, protocol string) *websocket.Conn {
	// Clear HTTP request deadlines only for a validated upgrade. Each WebSocket
	// write, ping and auth operation has its own bounded deadline below.
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		httpError(w, 400, "invalid_request")
		return nil
	}
	controller := http.NewResponseController(w)
	if controller.SetReadDeadline(time.Time{}) != nil || controller.SetWriteDeadline(time.Time{}) != nil {
		httpError(w, 503, "unavailable")
		return nil
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol}, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil
	}
	return conn
}

func (s *Service) serveHTTP(w http.ResponseWriter, r *http.Request) {
	profile, token, ok := s.authorizeSocket(w, r, Subprotocol)
	if !ok {
		return
	}
	conn := acceptSocket(w, r, Subprotocol)
	if conn == nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1024)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	p, failure := s.joinAuthenticated(profile, tokenTag(token), time.Now())
	if p == nil {
		_ = conn.Close(websocket.StatusTryAgainLater, failure)
		return
	}
	defer s.leave(p)
	written := make(chan struct{})
	go func() {
		defer close(written)
		defer cancel()
		defer conn.CloseNow()
		s.write(ctx, conn, p, token)
	}()
	defer func() { cancel(); _ = conn.CloseNow(); <-written }()
	window, commands := time.Now(), 0
	for {
		kind, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		cmd, err := decode(raw)
		if kind != websocket.MessageText || err != nil {
			_ = conn.Close(websocket.StatusPolicyViolation, "invalid_request")
			return
		}
		if time.Since(window) >= time.Minute {
			window, commands = time.Now(), 0
		}
		commands++
		if commands > 60 {
			_ = conn.Close(websocket.StatusPolicyViolation, "rate_limited")
			return
		}
		if current, err := s.authenticate(ctx, token); err != nil || current.AccountID != profile.AccountID {
			s.invalidatePeer(p)
			return
		}
		if cmd.Type == "invite" {
			s.prepareCallee(ctx, cmd.ToCIDN)
		}
		s.command(p, cmd, time.Now())
		if cmd.Type == "invite" {
			s.notifyWake(p)
		}
	}
}
func (s *Service) write(ctx context.Context, conn *websocket.Conn, p *peer, token string) {
	validate := time.NewTicker(2 * time.Second)
	ping := time.NewTicker(15 * time.Second)
	defer validate.Stop()
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.done:
			return
		case <-validate.C:
			if _, err := s.authenticate(ctx, token); err != nil {
				s.invalidatePeer(p)
				return
			}
		case event := <-p.out:
			if _, err := s.authenticate(ctx, token); err != nil {
				s.invalidatePeer(p)
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(writeCtx, conn, event)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

// Commands are flat string objects: rejecting unknown/duplicate keys here also
// rejects nested structures, nulls, extra JSON documents and ambiguous envelopes.
func decode(raw []byte) (Command, error) {
	invalid := accounts.ErrInvalid
	if len(raw) > 1024 || !utf8.Valid(raw) {
		return Command{}, invalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return Command{}, invalid
	}
	fields := map[string]string{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return Command{}, invalid
		}
		name, ok := key.(string)
		if !ok {
			return Command{}, invalid
		}
		if _, exists := fields[name]; exists {
			return Command{}, invalid
		}
		value, err := d.Token()
		text, ok := value.(string)
		if err != nil || !ok {
			return Command{}, invalid
		}
		fields[name] = text
	}
	last, err := d.Token()
	if err != nil || last != json.Delim('}') {
		return Command{}, invalid
	}
	if _, err := d.Token(); err != io.EOF || len(fields) != 3 {
		return Command{}, invalid
	}
	cmd := Command{Type: fields["type"], RequestID: fields["request_id"], ToCIDN: fields["to_cidn"], CallID: fields["call_id"]}
	if !validUUID(cmd.RequestID) {
		return Command{}, invalid
	}
	switch cmd.Type {
	case "invite":
		if _, ok := fields["to_cidn"]; !ok {
			return Command{}, invalid
		}
	case "accept", "reject", "cancel", "hangup":
		if !validUUID(cmd.CallID) {
			return Command{}, invalid
		}
	default:
		return Command{}, invalid
	}
	return cmd, nil
}
func validUUID(value string) bool {
	u, err := uuid.Parse(value)
	return err == nil && u != uuid.Nil && u.String() == value
}
