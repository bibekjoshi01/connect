package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"connect.local/api/src/transport"
)

type source struct {
	counts [3]int
	window time.Time
	seen   time.Time
}
type limiter struct {
	mu      sync.Mutex
	sources map[string]*source
	swept   time.Time
}

func (l *limiter) allow(peer string, category int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sources == nil {
		l.sources = make(map[string]*source)
	}
	if now.Sub(l.swept) >= time.Minute {
		for key, value := range l.sources {
			if now.Sub(value.seen) >= 10*time.Minute {
				delete(l.sources, key)
			}
		}
		l.swept = now
	}
	entry := l.sources[peer]
	if entry == nil {
		if len(l.sources) >= 10000 {
			return false
		}
		entry = &source{window: now}
		l.sources[peer] = entry
	}
	entry.seen = now
	if now.Sub(entry.window) >= time.Minute {
		entry.window = now
		entry.counts = [3]int{}
	}
	limit := [3]int{5, 20, 20}[category]
	if entry.counts[category] >= limit {
		return false
	}
	entry.counts[category]++
	return true
}

type httpAPI struct {
	service           *Service
	limiter           limiter
	allowLoopbackHTTP bool
}

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("/v1/", &httpAPI{service: s})
}

// RegisterDevelopmentRoutes allows HTTP only from a direct loopback peer.
// The API process also restricts its development listener to loopback addresses.
func (s *Service) RegisterDevelopmentRoutes(mux *http.ServeMux) {
	mux.Handle("/v1/", &httpAPI{service: s, allowLoopbackHTTP: true})
}

func loopbackPeer(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && net.ParseIP(host).IsLoopback()
}
func reply(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}
func failure(w http.ResponseWriter, err error) {
	code, public := http.StatusServiceUnavailable, ErrUnavailable
	switch {
	case errors.Is(err, ErrInvalid):
		code, public = http.StatusBadRequest, ErrInvalid
	case errors.Is(err, ErrUnauthorized):
		code, public = http.StatusUnauthorized, ErrUnauthorized
		w.Header().Set("WWW-Authenticate", "Bearer")
	case errors.Is(err, ErrConflict):
		code, public = http.StatusConflict, ErrConflict
	case errors.Is(err, ErrLimited):
		code, public = http.StatusTooManyRequests, ErrLimited
		w.Header().Set("Retry-After", "60")
	}
	reply(w, code, map[string]string{"error": public.Error()})
}
func bearer(r *http.Request) (string, error) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", ErrUnauthorized
	}
	parts := strings.Split(values[0], " ")
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", ErrUnauthorized
	}
	if _, err := DecodeValue(parts[1]); err != nil {
		return "", ErrUnauthorized
	}
	return parts[1], nil
}
func (a *httpAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if event, ok := requestEvent(r); ok && a.service.observer != nil {
		response := &observedResponse{ResponseWriter: w}
		w = response
		defer func() { a.service.observeResponse(event, response.status) }()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !transport.IsHTTPS(r) && !(a.allowLoopbackHTTP && loopbackPeer(r.RemoteAddr)) {
		reply(w, 400, map[string]string{"error": "https_required"})
		return
	}
	if r.URL.RawQuery != "" {
		failure(w, ErrInvalid)
		return
	}
	allowed := ""
	switch r.URL.Path {
	case "/v1/accounts", "/v1/sessions", "/v1/recovery", "/v1/me/password", "/v1/me/recovery-codes":
		allowed = "POST"
	case "/v1/me":
		allowed = "GET, PATCH"
	case "/v1/me/push-token":
		allowed = "PUT, DELETE"
	case "/v1/sessions/current":
		allowed = "DELETE"
	default:
		reply(w, 404, map[string]string{"error": "invalid_request"})
		return
	}
	if r.URL.Path != "/v1/me/push-token" && r.Method != allowed && !(r.URL.Path == "/v1/me" && (r.Method == http.MethodGet || r.Method == http.MethodPatch)) {
		w.Header().Set("Allow", allowed)
		reply(w, 405, map[string]string{"error": "invalid_request"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	public := r.URL.Path == "/v1/accounts" || r.URL.Path == "/v1/sessions" || r.URL.Path == "/v1/recovery"
	token := ""
	if !public {
		var err error
		token, err = bearer(r)
		if err != nil {
			failure(w, err)
			return
		}
	}
	if r.URL.Path == "/v1/me/push-token" {
		if r.Method == http.MethodDelete {
			if err := a.service.DeletePushToken(ctx, token); err != nil {
				failure(w, err)
				return
			}
			reply(w, 204, nil)
			return
		}
		if r.Method != http.MethodPut {
			w.Header().Set("Allow", "PUT, DELETE")
			reply(w, 405, map[string]string{"error": "invalid_request"})
			return
		}
		var body struct {
			Token string `json:"token"`
		}
		if decode(w, r, &body, "token") != nil {
			failure(w, ErrInvalid)
			return
		}
		if err := a.service.SetPushToken(ctx, token, body.Token); err != nil {
			failure(w, err)
			return
		}
		reply(w, 204, nil)
		return
	}
	if r.Method == http.MethodGet {
		result, err := a.service.Profile(ctx, token)
		if err != nil {
			failure(w, err)
			return
		}
		reply(w, 200, result)
		return
	}
	if r.Method == http.MethodDelete {
		if err := a.service.Logout(ctx, token); err != nil {
			failure(w, err)
			return
		}
		reply(w, 204, nil)
		return
	}
	category := 2
	if r.URL.Path == "/v1/accounts" {
		category = 0
	} else if r.URL.Path == "/v1/sessions" {
		category = 1
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || net.ParseIP(peer) == nil {
		failure(w, ErrInvalid)
		return
	}
	if !a.limiter.allow(net.ParseIP(peer).String(), category, time.Now()) {
		failure(w, ErrLimited)
		return
	}
	switch r.URL.Path {
	case "/v1/accounts":
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if decode(w, r, &body, "username", "password") != nil {
			failure(w, ErrInvalid)
			return
		}
		result, err := a.service.Register(ctx, body.Username, body.Password)
		if err != nil {
			failure(w, err)
			return
		}
		reply(w, 201, result)
	case "/v1/sessions":
		var body struct {
			CIDN     string `json:"cidn"`
			Password string `json:"password"`
		}
		if decode(w, r, &body, "cidn", "password") != nil {
			failure(w, ErrInvalid)
			return
		}
		result, err := a.service.Login(ctx, body.CIDN, body.Password, peer)
		if err != nil {
			failure(w, err)
			return
		}
		reply(w, 200, result)
	case "/v1/me":
		var body struct {
			Username string `json:"username"`
		}
		if decode(w, r, &body, "username") != nil {
			failure(w, ErrInvalid)
			return
		}
		result, err := a.service.Rename(ctx, token, body.Username)
		if err != nil {
			failure(w, err)
			return
		}
		reply(w, 200, result)
	case "/v1/me/password":
		var body struct {
			Current string `json:"current_password"`
			New     string `json:"new_password"`
		}
		if decode(w, r, &body, "current_password", "new_password") != nil {
			failure(w, ErrInvalid)
			return
		}
		if err := a.service.ChangePassword(ctx, token, body.Current, body.New); err != nil {
			failure(w, err)
			return
		}
		reply(w, 204, nil)
	case "/v1/me/recovery-codes":
		var body struct {
			Current string `json:"current_password"`
		}
		if decode(w, r, &body, "current_password") != nil {
			failure(w, ErrInvalid)
			return
		}
		result, err := a.service.ReplaceCodes(ctx, token, body.Current)
		if err != nil {
			failure(w, err)
			return
		}
		reply(w, 200, map[string]any{"recovery_codes": result})
	case "/v1/recovery":
		var body struct {
			Code string `json:"recovery_code"`
			New  string `json:"new_password"`
		}
		if decode(w, r, &body, "recovery_code", "new_password") != nil {
			failure(w, ErrInvalid)
			return
		}
		result, err := a.service.Recover(ctx, body.Code, body.New)
		if err != nil {
			failure(w, err)
			return
		}
		reply(w, 200, result)
	}
}
func decode(w http.ResponseWriter, r *http.Request, target any, fields ...string) error {
	media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return ErrInvalid
	}
	for key, value := range params {
		if key != "charset" || !strings.EqualFold(value, "utf-8") {
			return ErrInvalid
		}
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	if err != nil || !utf8.Valid(raw) {
		return ErrInvalid
	}
	tokens := json.NewDecoder(bytes.NewReader(raw))
	if uniqueJSON(tokens, 0) != nil {
		return ErrInvalid
	}
	if _, err = tokens.Token(); err != io.EOF {
		return ErrInvalid
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || len(envelope) != len(fields) {
		return ErrInvalid
	}
	for _, field := range fields {
		value, ok := envelope[field]
		if !ok || bytes.Equal(value, []byte("null")) {
			return ErrInvalid
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil {
		return ErrInvalid
	}
	return nil
}

// JSON duplicate keys are rejected recursively, including credential responses.
// Nesting is bounded independently of the body-size bound.
func uniqueJSON(d *json.Decoder, depth int) error {
	if depth > 32 {
		return ErrInvalid
	}
	token, err := d.Token()
	if err != nil {
		return ErrInvalid
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return ErrInvalid
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return ErrInvalid
			}
			seen[name] = true
			if uniqueJSON(d, depth+1) != nil {
				return ErrInvalid
			}
		}
	case '[':
		for d.More() {
			if uniqueJSON(d, depth+1) != nil {
				return ErrInvalid
			}
		}
	default:
		return ErrInvalid
	}
	_, err = d.Token()
	if err != nil {
		return ErrInvalid
	}
	return nil
}
