package signaling

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connect.local/api/src/accounts"
	"github.com/google/uuid"
)

// Opt-in cross-repository test: two actual Dart controllers talk to this Go
// service. Synthetic sessions replace PostgreSQL auth only. No public service,
// production account, phone or microphone is accessed.
func TestMobileSignalingInterop(t *testing.T) {
	clientRoot := os.Getenv("CONNECT_CLIENT_DIR")
	if clientRoot == "" {
		t.Skip("set CONNECT_CLIENT_DIR or use make signaling-interop")
	}
	clientRoot, err := filepath.Abs(clientRoot)
	if err != nil {
		t.Fatal("resolve client checkout")
	}
	if _, err := os.Stat(filepath.Join(clientRoot, "app/test/signaling_interop_test.dart")); err != nil {
		t.Fatal("client checkout lacks signaling interop test")
	}
	flutter := filepath.Join(clientRoot, ".tools/flutter/bin/flutter")
	if _, err := os.Stat(flutter); err != nil {
		flutter, err = exec.LookPath("flutter")
		if err != nil {
			t.Fatal("Flutter is not installed")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	caller := accounts.Session{Token: accounts.RandomValue(), ExpiresAt: time.Now().Add(time.Hour), Profile: accounts.Profile{AccountID: uuid.NewString(), Username: "interop_a", CIDN: "0123456789"}}
	callee := accounts.Session{Token: accounts.RandomValue(), ExpiresAt: time.Now().Add(time.Hour), Profile: accounts.Profile{AccountID: uuid.NewString(), Username: "interop_b", CIDN: "9876543210"}}
	profiles := map[string]accounts.Profile{caller.Token: caller.Profile, callee.Token: callee.Profile}
	s := New(func(ctx context.Context, token string) (accounts.Profile, error) {
		if p, ok := profiles[token]; ok {
			return p, nil
		}
		return accounts.Profile{}, accounts.ErrUnauthorized
	}, true)
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)
	server := httptest.NewServer(mux)
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	defer func() { cancel(); s.Close(); <-done; server.Close() }()
	fixture := struct {
		Origin         string `json:"origin"`
		Caller, Callee accounts.Session
	}{Origin: server.URL, Caller: caller, Callee: callee}
	raw, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal("encode test fixture")
	}
	path := filepath.Join(t.TempDir(), "signaling.json")
	if os.WriteFile(path, raw, 0o600) != nil {
		t.Fatal("write private test fixture")
	}
	cmd := exec.CommandContext(ctx, flutter, "test", "--no-pub", "test/signaling_interop_test.dart")
	cmd.Dir = filepath.Join(clientRoot, "app")
	cmd.Env = append(os.Environ(), "CONNECT_SIGNALING_FIXTURE="+path, "XDG_CONFIG_HOME="+filepath.Join(clientRoot, ".cache/config"))
	if info, err := os.Stat(filepath.Join(clientRoot, ".cache/pub")); err == nil && info.IsDir() {
		cmd.Env = append(cmd.Env, "PUB_CACHE="+filepath.Join(clientRoot, ".cache/pub"))
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		safe := strings.NewReplacer(caller.Token, "[test-token]", callee.Token, "[test-token]", caller.Profile.CIDN, "[test-cidn]", callee.Profile.CIDN, "[test-cidn]").Replace(string(output))
		t.Fatalf("Dart/Go signaling interop failed: %s", safe)
	}
	// Verify that the subprocess actually exercised this service, rather than
	// passing only because an opt-in Dart test was accidentally skipped.
	s.mu.Lock()
	defer s.mu.Unlock()
	reasons := map[string]bool{}
	for _, call := range s.calls {
		if call.state != "ended" {
			t.Fatal("Dart client left an active call")
		}
		reasons[call.reason] = true
	}
	connectedVoice := false
	for _, c := range s.calls {
		if c.version >= 4 && c.reason == "hangup" {
			connectedVoice = true
		}
	}
	if len(s.calls) != 5 || !connectedVoice || !reasons["hangup"] || !reasons["rejected"] || !reasons["cancelled"] || !reasons["disconnected"] {
		t.Fatal("Dart clients did not exercise all expected call transitions")
	}
}
