//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"connect.local/api/src/accounts"
)

func testSocketAccountProcess(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "connect-process-socket-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(directory)
	path := filepath.Join(directory, "api.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	listener.SetUnlinkOnClose(false) // The service manager owns this path.
	defer listener.Close()
	file, err := listener.File()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	binary, err := filepath.Abs(os.Getenv("CONNECT_API_TEST_BINARY"))
	if err != nil || os.Getenv("CONNECT_API_TEST_BINARY") == "" {
		t.Fatal("build the API with make integration")
	}
	environment := "test"
	if strings.Contains(os.Getenv("TEST_DATABASE_URL"), "sslmode=verify-full") {
		environment = "production"
	}
	cmd := exec.Command("/bin/sh", "-c", `LISTEN_PID=$$; export LISTEN_PID; exec "$@"`, "connect-api", binary)
	cmd.Dir = directory
	cmd.ExtraFiles = []*os.File{file}
	cmd.Env = []string{"APP_ENV=" + environment, "API_LISTEN_ADDR=unix:" + path, "DATABASE_URL=" + os.Getenv("TEST_DATABASE_URL"), "LISTEN_FDS=1", "AUTH_ENABLED=false"}
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if cmd.Start() != nil {
		t.Fatal("start socket-activated API")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	exited := false
	t.Cleanup(func() {
		if !exited {
			_ = cmd.Process.Kill()
			<-done
		}
	})
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second}
	ready := false
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		response, err := client.Get("http://localhost/readyz")
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
		select {
		case <-done:
			exited = true
			t.Fatal("socket API exited before readiness")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("socket API did not become ready")
	}
	call := func(method, route string, body any, proxy bool, want int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		request, _ := http.NewRequest(method, "http://localhost"+route, bytes.NewReader(raw))
		request.Header.Set("Content-Type", "application/json")
		if proxy {
			request.Header.Set("X-Real-IP", "203.0.113.8")
			request.Header.Set("X-Forwarded-Proto", "https")
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal("socket API request failed")
		}
		result, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("%s socket status=%d, want %d", route, response.StatusCode, want)
		}
		return result
	}
	call("GET", "/v1/me", nil, false, 400)
	call("GET", "/v1/me", nil, true, 401)
	call("GET", "/docs", nil, true, 404)
	var session accounts.Session
	raw := call("POST", "/v1/accounts", map[string]string{"username": "process_socket", "password": "a socket integration test phrase"}, true, 201)
	if json.Unmarshal(raw, &session) != nil || session.Profile.CIDN == "" {
		t.Fatal("invalid socket registration response")
	}
	t.Run("real Nginx HTTPS proxy", func(t *testing.T) { testNginxSocketProxy(t, path, session) })
	if cmd.Process.Signal(syscall.SIGTERM) != nil {
		t.Fatal("signal socket API")
	}
	select {
	case err := <-done:
		exited = true
		if err != nil {
			t.Fatal("socket API shutdown failed")
		}
	case <-time.After(7 * time.Second):
		t.Fatal("socket shutdown timed out")
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("API removed the manager-owned socket")
	}
	if strings.Contains(logs.String(), session.Token) || strings.Contains(logs.String(), session.Profile.CIDN) || strings.Contains(logs.String(), os.Getenv("TEST_DATABASE_URL")) {
		t.Fatal("socket lifecycle logs leaked credentials")
	}
}

func testNginxSocketProxy(t *testing.T, socketPath string, session accounts.Session) {
	binary := os.Getenv("CONNECT_TEST_NGINX_BINARY")
	if binary == "" {
		t.Skip("set CONNECT_TEST_NGINX_BINARY to validate real Nginx")
	}
	cert, key, pool := localCertificate(t)
	directory := t.TempDir()
	port := func() string {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		return strings.TrimPrefix(listener.Addr().String(), "127.0.0.1:")
	}
	httpPort, httpsPort := port(), port()
	raw, err := os.ReadFile("testdata/nginx.conf")
	if err != nil {
		t.Fatal(err)
	}
	config := strings.NewReplacer(
		"listen 80;", "listen 127.0.0.1:"+httpPort+";",
		"listen [::]:80;", "",
		"listen 443 ssl;", "listen 127.0.0.1:"+httpsPort+" ssl;",
		"listen [::]:443 ssl;", "",
		"/run/connect-server/api.sock", socketPath,
		"/etc/letsencrypt/live/api.example.com/fullchain.pem", cert,
		"/etc/letsencrypt/live/api.example.com/privkey.pem", key,
		"/var/log/nginx/connect-server.access.log", filepath.Join(directory, "access.log"),
	).Replace(string(raw))
	config = "pid " + filepath.Join(directory, "nginx.pid") + ";\nerror_log stderr;\nevents {}\nhttp {\n" + config + "\n}\n"
	path := filepath.Join(directory, "nginx.conf")
	if os.WriteFile(path, []byte(config), 0600) != nil {
		t.Fatal("write Nginx test config")
	}
	check := exec.Command(binary, "-e", "stderr", "-t", "-p", directory+"/", "-c", path)
	if output, err := check.CombinedOutput(); err != nil {
		t.Fatalf("Nginx configuration invalid: %s", output)
	}
	cmd := exec.Command(binary, "-e", "stderr", "-p", directory+"/", "-c", path, "-g", "daemon off; master_process off;")
	if cmd.Start() != nil {
		t.Fatal("start isolated Nginx")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	})
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base := "https://127.0.0.1:" + httpsPort
	ready := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		response, err := client.Get(base + "/v1/me")
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == 401 {
				ready = true
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("Nginx HTTPS did not reach protected API")
	}
	testProxiedCall(t, client, base, session)
	for _, route := range []string{"/docs", "/metrics", "/healthz", "/readyz", "/.env"} {
		response, err := client.Get(base + route)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != 404 {
			t.Fatal("private endpoint exposed through Nginx: " + route)
		}
	}
	for i := 0; i < 11; i++ {
		body, _ := json.Marshal(map[string]string{"cidn": session.Profile.CIDN, "password": "wrong"})
		request, _ := http.NewRequest("POST", base+"/v1/sessions", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Real-IP", "198.51.100."+strings.Repeat("1", i%3+1))
		request.Header.Set("X-Forwarded-For", "203.0.113.99")
		request.Header.Set("X-Forwarded-Proto", "http")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		want := 401
		if i == 10 {
			want = 429
		}
		if response.StatusCode != want {
			t.Fatal("Nginx did not overwrite attacker-controlled proxy headers")
		}
	}
	response, err := client.Get("http://127.0.0.1:" + httpPort + "/v1/me")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 308 {
		t.Fatal("plain HTTP was not redirected to HTTPS")
	}
}
