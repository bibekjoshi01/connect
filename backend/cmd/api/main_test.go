package main

import (
	"bytes"
	"log"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartupRequiresTLSRegardlessOfOldAuthFlag(t *testing.T) {
	for _, tc := range []struct {
		name, flag, cert, key, want string
	}{
		{"missing pair", "", "", "", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required"},
		{"old false flag cannot bypass TLS", "false", "", "", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required"},
		{"missing key", "", "certificate.pem", "", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required"},
		{"missing certificate", "", "", "private.key", "API_TLS_CERT_FILE and API_TLS_KEY_FILE are required"},
		{"invalid pair", "", "certificate.pem", "private.key", "API TLS certificate/key could not be loaded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://connect:unused@127.0.0.1/connect?sslmode=disable")
			t.Setenv("APP_ENV", "test")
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

func TestTransportLogRedactsPeerAndError(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	log.New(transportLog{logger}, "", 0).Print("TLS handshake error from 192.0.2.1:1234 with credential=secret")
	text := output.String()
	if !strings.Contains(text, "http transport error") || strings.Contains(text, "192.0.2.1") || strings.Contains(text, "secret") {
		t.Fatal("transport log leaked untrusted connection details")
	}
}
