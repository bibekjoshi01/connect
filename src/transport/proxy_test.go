package transport

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func unixTestListener(t *testing.T) (*net.UnixListener, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix production transport")
	}
	directory, err := os.MkdirTemp("/tmp", "connect-socket-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	path := filepath.Join(directory, "api.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener, path
}

func TestUnixProxyRequiresRealUnixConnectionAndValidatedHeaders(t *testing.T) {
	listener, path := unixTestListener(t)
	server := &http.Server{ConnContext: UnixConnContext(path), Handler: UnixProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			if IsHTTPS(r) {
				t.Error("local health check must not fabricate TLS")
			}
		} else {
			if !IsHTTPS(r) || r.TLS != nil || r.RemoteAddr != "203.0.113.9:0" {
				t.Error("proxy security context or client address lost")
			}
			if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" {
				t.Error("untrusted forwarded headers retained")
			}
		}
		w.WriteHeader(200)
	}))}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	for _, tc := range []struct {
		name, path     string
		peers, schemes []string
		want           int
	}{
		{"valid proxy", "/v1/me", []string{"203.0.113.9"}, []string{"https"}, 200},
		{"local health", "/healthz", nil, nil, 200},
		{"missing proxy headers", "/v1/me", nil, nil, 400},
		{"plaintext origin", "/v1/me", []string{"203.0.113.9"}, []string{"http"}, 400},
		{"invalid source", "/v1/me", []string{"attacker.invalid"}, []string{"https"}, 400},
		{"duplicate source", "/v1/me", []string{"203.0.113.9", "192.0.2.9"}, []string{"https"}, 400},
		{"source list", "/v1/me", []string{"203.0.113.9,192.0.2.9"}, []string{"https"}, 400},
		{"duplicate scheme", "/v1/me", []string{"203.0.113.9"}, []string{"https", "https"}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request, _ := http.NewRequest("GET", "http://localhost"+tc.path, nil)
			request.Header["X-Real-Ip"] = tc.peers
			request.Header["X-Forwarded-Proto"] = tc.schemes
			request.Header.Set("X-Forwarded-For", "192.0.2.99")
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode != tc.want {
				t.Fatalf("status=%d, want %d", response.StatusCode, tc.want)
			}
		})
	}
}

func TestForwardedHeadersNeverAuthenticateTCPAsUnixProxy(t *testing.T) {
	handler := UnixProxy(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("TCP client bypassed proxy boundary") }))
	server := httptest.NewServer(handler)
	defer server.Close()
	request, _ := http.NewRequest("GET", server.URL+"/v1/me", nil)
	request.Header.Set("X-Real-IP", "203.0.113.9")
	request.Header.Set("X-Forwarded-Proto", "https")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 400 {
		t.Fatal("forged proxy headers accepted over TCP")
	}
}

func TestSystemdListenerFailsClosedWithoutActivation(t *testing.T) {
	t.Setenv("LISTEN_PID", "0")
	t.Setenv("LISTEN_FDS", "1")
	if _, err := SystemdListener("/run/connect-server/api.sock"); err == nil {
		t.Fatal("accepted a socket for another process")
	}
}

func TestInheritedUnixDescriptorMustMatchConfiguredSocket(t *testing.T) {
	listener, path := unixTestListener(t)
	file, err := listener.File()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	duplicate, err := unixListenerFromFile(file, path)
	if err != nil {
		t.Fatal(err)
	}
	_ = duplicate.Close()
	if _, err = os.Stat(path); err != nil {
		t.Fatal("closing inherited listener removed systemd socket")
	}
	if _, err = unixListenerFromFile(file, path+".wrong"); err == nil {
		t.Fatal("accepted a different socket path")
	}
	tcp, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	tcpFile, err := tcp.File()
	if err != nil {
		t.Fatal(err)
	}
	defer tcpFile.Close()
	if _, err = unixListenerFromFile(tcpFile, path); err == nil {
		t.Fatal("accepted TCP as trusted Unix proxy")
	}
}
