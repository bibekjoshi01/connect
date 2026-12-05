//go:build integration

package integration

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Starts the built executable over development HTTP and verified test HTTPS.
// Both modes must keep account authentication enabled, including with a stale flag.
func testAccountProcess(t *testing.T) {
	for _, environment := range []string{"development", "test"} {
		for _, legacyFlag := range []bool{false, true} {
			name := environment + "/without auth flag"
			if legacyFlag {
				name = environment + "/old false flag cannot disable auth"
			}
			t.Run(name, func(t *testing.T) { testAccountProcessCase(t, environment, legacyFlag) })
		}
	}
	t.Run("systemd Unix socket", testSocketAccountProcess)
}
func testAccountProcessCase(t *testing.T, environment string, legacyFlag bool) {
	t.Helper()
	scheme := "http"
	certFile, keyFile := "", ""
	var pool *x509.CertPool
	if environment != "development" {
		scheme = "https"
		certFile, keyFile, pool = localCertificate(t)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	binary := os.Getenv("CONNECT_API_TEST_BINARY")
	if binary == "" {
		t.Fatal("Use make integration at the server root to build and select the test executable")
	}
	binary, err = filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary)
	cmd.Dir = t.TempDir() // Embedded docs must not depend on the checkout directory.
	cmd.Env = []string{"APP_ENV=" + environment, "DATABASE_URL=" + os.Getenv("TEST_DATABASE_URL"), "API_LISTEN_ADDR=" + addr,
		"API_TLS_CERT_FILE=" + certFile, "API_TLS_KEY_FILE=" + keyFile}
	if legacyFlag {
		cmd.Env = append(cmd.Env, "AUTH_ENABLED=false")
	}
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if cmd.Start() != nil {
		t.Fatal("start built API; run make integration to build its prerequisite")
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
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second}
	baseURL := scheme + "://" + addr
	deadline := time.Now().Add(5 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		response, err := client.Get(baseURL + "/readyz")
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
			t.Fatal("API exited before readiness")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("API did not become ready over " + scheme)
	}
	for _, path := range []string{"/docs", "/docs/openapi/accounts-v1.yaml", "/docs/swagger-ui-bundle.js"} {
		response, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatal("documentation request failed")
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		want := http.StatusNotFound
		if environment == "development" {
			want = http.StatusOK
		}
		if response.StatusCode != want {
			t.Fatalf("%s documentation status = %d, want %d", environment, response.StatusCode, want)
		}
	}
	response, err := client.Get(baseURL + "/v1/me")
	if err != nil {
		t.Fatal("protected-profile request failed")
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatal("protected account route did not require a session")
	}
	username := "process_" + environment
	if legacyFlag {
		username += "_legacyflag"
	}
	payload, _ := json.Marshal(map[string]string{"username": username, "password": "a process integration test phrase"})
	response, err = client.Post(baseURL+"/v1/accounts", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal("registration failed")
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != 201 || !bytes.Contains(body, []byte(`"recovery_codes"`)) {
		t.Fatal("account routes were not always available in built API")
	}
	t.Run("authenticated signaling", func(t *testing.T) {
		testProcessSignaling(t, client, baseURL, body, "signal_"+environment+fmt.Sprint(legacyFlag))
	})
	if cmd.Process.Signal(syscall.SIGTERM) != nil {
		t.Fatal("signal API")
	}
	select {
	case err := <-done:
		exited = true
		if err != nil {
			t.Fatal("API shutdown failed")
		}
	case <-time.After(7 * time.Second):
		t.Fatal("API shutdown exceeded deadline")
	}
	text := logs.String()
	if !strings.Contains(text, `"event":"registration"`) || !strings.Contains(text, "api stopped") || !strings.Contains(text, baseURL) || strings.Contains(text, os.Getenv("TEST_DATABASE_URL")) || strings.Contains(text, username) || strings.Contains(text, "127.0.0.1:") && strings.Contains(text, "TLS handshake") {
		t.Fatal("unexpected or sensitive lifecycle log")
	}
	// The process account is isolated test data, cleared by the account test suite.
}
func localCertificate(t *testing.T) (string, string, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Connect local integration test"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	certFile, keyFile := filepath.Join(directory, "local-cert.pem"), filepath.Join(directory, "local-key.pem")
	if os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600) != nil || os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}), 0600) != nil {
		t.Fatal("write temporary TLS test material")
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(certificate)
	return certFile, keyFile, pool
}
