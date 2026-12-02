package accounts

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUsername(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{{"Alice_7", "alice_7"}, {"ab", ""}, {" alice", ""}, {"a-b", ""}, {"1alice", ""}, {"álIce", ""}, {strings.Repeat("a", 33), ""}} {
		got, err := Username(tc.raw)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("unexpected username validation for %q", tc.raw)
		}
	}
}
func TestRandomValueAndDigest(t *testing.T) {
	a, b := RandomValue(), RandomValue()
	if a == b {
		t.Fatal("repeated random value")
	}
	bytes, err := DecodeValue(a)
	if err != nil || len(bytes) != 32 {
		t.Fatal("invalid generated value")
	}
	for _, bad := range []string{"", a + "=", strings.Repeat("_", 43), strings.Repeat("x", 44)} {
		if _, err := DecodeValue(bad); err == nil {
			t.Fatal("accepted noncanonical value")
		}
	}
	digest, err := Digest(a)
	if err != nil || len(digest) != 32 || string(digest) == string(bytes) {
		t.Fatal("invalid digest")
	}
}
func TestStrictJSON(t *testing.T) {
	for _, body := range []string{
		`{"username":"alice","username":"bob"}`, `{"Username":"alice"}`, `{"username":"alice","extra":true}`,
		`{"username":null}`, `{"username":"alice"} {}`, `[]`, `null`, `{"username":123}`, strings.Repeat(" ", 32769),
		`{"username":{"nested":1,"nested":2}}`, string([]byte{'{', '"', 'u', '"', ':', '"', 0xff, '"', '}'}),
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var value struct {
			Username string `json:"username"`
		}
		if decode(httptest.NewRecorder(), r, &value, "username") == nil {
			t.Fatal("accepted invalid JSON envelope")
		}
	}
}
func TestHTTPSAndBearerBoundaries(t *testing.T) {
	service := New(nil)
	mux := http.NewServeMux()
	service.RegisterRoutes(mux)
	for _, tc := range []struct {
		path, auth string
		tls        bool
		want       int
	}{
		{"/v1/me", "", false, 400}, {"/v1/me", "", true, 401}, {"/v1/me", "Bearer invalid", true, 401},
		{"/v1/me?token=never-accepted", "", true, 400},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.tls {
			r.TLS = &tls.ConnectionState{}
		}
		r.Header.Set("Authorization", tc.auth)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("incorrect authentication boundary")
		}
	}
}
func TestDevelopmentHTTPRequiresLoopbackAndStillAuthenticates(t *testing.T) {
	service := New(nil)
	mux := http.NewServeMux()
	service.RegisterDevelopmentRoutes(mux)
	for _, tc := range []struct {
		name, peer string
		want       int
	}{
		{"IPv4 loopback", "127.0.0.1:1234", 401},
		{"IPv6 loopback", "[::1]:1234", 401},
		{"remote peer", "192.0.2.1:1234", 400},
		{"invalid peer", "invalid", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://127.0.0.1:8080/v1/me", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			r.Header.Set("X-Forwarded-Proto", "https")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("development HTTP bypassed transport or authentication checks")
			}
			if tc.want == 401 && w.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("loopback HTTP must still require authentication")
			}
		})
	}
}

func TestFirstAccountAPIVersion(t *testing.T) {
	mux := http.NewServeMux()
	New(nil).RegisterDevelopmentRoutes(mux)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/v1/me", http.StatusUnauthorized},
		{"/v2/me", http.StatusNotFound},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s status = %d, want %d", tc.path, w.Code, tc.want)
		}
	}
}

func TestSourceLimiterAndEviction(t *testing.T) {
	l := limiter{}
	now := time.Now()
	for i := 0; i < 5; i++ {
		if !l.allow("127.0.0.1", 0, now) {
			t.Fatal("early limit")
		}
	}
	if l.allow("127.0.0.1", 0, now) {
		t.Fatal("registration limit ignored")
	}
	if !l.allow("127.0.0.1", 1, now) {
		t.Fatal("unrelated bucket exhausted")
	}
	if !l.allow("127.0.0.1", 0, now.Add(time.Minute)) {
		t.Fatal("window not reset")
	}
	l.sources = make(map[string]*source)
	for i := 0; i < 10000; i++ {
		l.sources[string(rune(i))] = &source{seen: now}
	}
	if l.allow("new source", 1, now) {
		t.Fatal("source capacity unbounded")
	}
	if !l.allow("new source", 1, now.Add(11*time.Minute)) {
		t.Fatal("idle entries not evicted")
	}
}
func TestVerificationConcurrencyBound(t *testing.T) {
	s := New(nil)
	for i := 0; i < 8; i++ {
		if err := s.acquire(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.acquire(context.Background()); !errors.Is(err, ErrLimited) {
		t.Fatal("excess KDF work admitted")
	}
	s.release()
	if err := s.acquire(context.Background()); err != nil {
		t.Fatal("slot not released")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.acquire(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatal("canceled work admitted")
	}
}

func TestDependencyErrorsAreRedacted(t *testing.T) {
	w := httptest.NewRecorder()
	failure(w, errors.New("postgres://private:password@internal/database"))
	if w.Code != 503 || strings.Contains(w.Body.String(), "password") || strings.Contains(w.Body.String(), "internal") {
		t.Fatal("dependency error disclosed")
	}
}
func TestForwardedSourceIsNotTrusted(t *testing.T) {
	service := New(nil)
	api := &httpAPI{service: service}
	for i := 0; i < 5; i++ {
		if !api.limiter.allow("127.0.0.1", 0, time.Now()) {
			t.Fatal("unexpected limiter admission")
		}
	}
	r := httptest.NewRequest("POST", "https://connect.test/v1/accounts", strings.NewReader(`{"username":"alice"}`))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "192.0.2.1")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 429 {
		t.Fatal("forwarded header bypassed source limit")
	}
}
