package main

import (
	"bytes"
	"log"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"connect.local/api/src/config"
)

func TestNonDevelopmentStartupRequiresTLSRegardlessOfOldAuthFlag(t *testing.T) {
	for _, tc := range []struct {
		name, environment, flag, cert, key, want string
	}{
		{"test missing pair", "test", "", "", "", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required outside development"},
		{"production cannot bypass TLS", "production", "false", "", "", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required outside development"},
		{"missing key", "production", "", "certificate.pem", "", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required outside development"},
		{"missing certificate", "production", "", "", "private.key", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required outside development"},
		{"invalid pair", "production", "", "certificate.pem", "private.key", "API TLS certificate/key could not be loaded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode := "disable"
			if tc.environment == "production" {
				mode = "verify-full"
			}
			t.Setenv("DATABASE_URL", "postgres://connect:unused@127.0.0.1/connect?sslmode="+mode)
			t.Setenv("APP_ENV", tc.environment)
			t.Setenv("API_LISTEN_ADDR", "127.0.0.1:8443")
			t.Setenv("AUTH_ENABLED", tc.flag)
			for _, key := range []string{"DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS", "DB_CONNECT_TIMEOUT", "DB_STARTUP_TIMEOUT", "DB_READY_TIMEOUT", "DB_MIGRATION_TIMEOUT"} {
				t.Setenv(key, "")
			}
			directory := t.TempDir()
			cert, key := "", ""
			if tc.cert != "" {
				cert = filepath.Join(directory, tc.cert)
			}
			if tc.key != "" {
				key = filepath.Join(directory, tc.key)
			}
			t.Setenv("API_TLS_CERT_FILE", cert)
			t.Setenv("API_TLS_KEY_FILE", key)
			var output bytes.Buffer
			err := run(slog.New(slog.NewJSONHandler(&output, nil)))
			if err == nil || err.Error() != tc.want {
				t.Fatalf("startup error = %v, want %s", err, tc.want)
			}
		})
	}
}

func TestDevelopmentDoesNotRequireOrLoadCertificates(t *testing.T) {
	for _, paths := range [][2]string{{"", ""}, {"missing-cert.pem", "missing-private.key"}, {"missing-cert.pem", ""}} {
		cfg, err := apiTLSConfig(config.Config{Environment: "development"}, paths[0], paths[1])
		if err != nil || cfg != nil {
			t.Fatal("development must use HTTP without reading certificates")
		}
	}
}

func TestTransportLogRedactsPeerAndError(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	log.New(transportLog{logger}, "", 0).Print("TLS handshake error from 192.0.2.1:1234 with credential=secret")
	text := output.String()
	if !strings.Contains(text, "http transport error") || strings.Contains(text, "192.0.2.1") || strings.Contains(text, "secret") {
		t.Fatal("transport log leaked untrusted connection details")
	}
}

func TestSystemdUnixTransportUsesNginxTLS(t *testing.T) {
	tlsConfig, err := apiTLSConfig(config.Config{Environment: "production", SocketPath: "/run/connect-server/api.sock"}, "missing-cert.pem", "missing-key.pem")
	if err != nil || tlsConfig != nil {
		t.Fatal("Unix socket transport must use Nginx TLS")
	}
}
