package httpserver

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connect.local/api/contracts"
)

func TestDocumentationOnlyInDevelopment(t *testing.T) {
	paths := []struct{ path, contentType string }{
		{"/docs", "text/html"},
		{"/docs/", "text/html"},
		{"/docs/swagger-ui.css", "text/css"},
		{"/docs/swagger-ui-bundle.js", "text/javascript"},
		{"/docs/swagger-ui-standalone-preset.js", "text/javascript"},
		{"/docs/init.js", "text/javascript"},
		{"/docs/openapi/accounts-v1.yaml", "application/yaml"},
		{"/docs/openapi/health-v1.yaml", "application/yaml"},
	}
	for _, environment := range []string{"", "development", "test", "production", "Development"} {
		t.Run(environment, func(t *testing.T) {
			handler := New("unused", Options{Environment: environment}).Handler
			for _, path := range paths {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path.path, nil))
				if environment != "development" {
					if w.Code != http.StatusNotFound {
						t.Fatalf("%s exposed outside development: %d", path.path, w.Code)
					}
					continue
				}
				if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), path.contentType) || w.Body.Len() == 0 {
					t.Fatalf("%s did not serve its documentation resource", path.path)
				}
				if w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
					t.Fatal("documentation must use local resources without caching credentials")
				}
			}
		})
	}
}

func TestDocumentationServesCanonicalContracts(t *testing.T) {
	handler := New("unused", Options{Environment: "development"}).Handler
	for _, spec := range []struct{ path, file string }{
		{"/docs/openapi/accounts-v1.yaml", "rest/accounts-v1.openapi.yaml"},
		{"/docs/openapi/health-v1.yaml", "rest/health-v1.openapi.yaml"},
	} {
		want, err := contracts.Files.ReadFile(spec.file)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, spec.path, nil))
		if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) {
			t.Fatal("documentation drifted from the canonical API contract")
		}
	}
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/docs/unknown", http.StatusNotFound},
		{http.MethodGet, "/docs/VERSION", http.StatusNotFound},
		{http.MethodPost, "/docs", http.StatusMethodNotAllowed},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.want {
			t.Fatalf("%s %s returned %d, want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
}
