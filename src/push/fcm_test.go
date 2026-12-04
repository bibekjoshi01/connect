package push

import (
	"connect.local/api/src/accounts"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFCMRequestContainsOnlyBoundedWakeupMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("invalid push request")
		}
		message := body["message"].(map[string]any)
		data := message["data"].(map[string]any)
		if data["kind"] != "incoming_call" || len(data) != 5 {
			t.Fatal("wrong push fields")
		}
		android := message["android"].(map[string]any)
		if android["priority"] != "high" {
			t.Fatal("not time-sensitive")
		}
		if strings.Contains(r.URL.String(), "synthetic-address") {
			t.Fatal("push address in URL")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	s := &Sender{client: server.Client(), endpoint: server.URL}
	if s.Send(context.Background(), accounts.PushTarget{Address: "synthetic-address"}, "test-call", accounts.Profile{CIDN: "0123456789", Username: "alice"}, time.Now().Add(time.Minute), false) != nil {
		t.Fatal("push request failed")
	}
}
func TestPushErrorNeverReturnsRemoteData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "private-token-secret", 503) }))
	defer server.Close()
	s := &Sender{client: server.Client(), endpoint: server.URL}
	err := s.Send(context.Background(), accounts.PushTarget{Address: "synthetic-address"}, "id", accounts.Profile{}, time.Now().Add(3*time.Second), false)
	if err != ErrUnavailable {
		t.Fatal("unsanitized push error")
	}
}
