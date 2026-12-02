package accounts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestPasswordBlocklistSnapshot(t *testing.T) {
	raw, err := os.ReadFile("password-blocklist.json")
	if err != nil {
		t.Fatal(err)
	}
	var metadata struct {
		Entries  int    `json:"entries"`
		Eligible int    `json:"source_eligible_entries"`
		SHA256   string `json:"sha256"`
	}
	if json.Unmarshal(raw, &metadata) != nil || metadata.Eligible < 1000 {
		t.Fatal("missing maintained common-password snapshot")
	}
	digest := sha256.Sum256([]byte(commonPasswords))
	if hex.EncodeToString(digest[:]) != metadata.SHA256 {
		t.Fatal("blocklist differs from its pinned provenance")
	}
	entries := strings.Split(strings.TrimSuffix(commonPasswords, "\n"), "\n")
	if len(entries) != metadata.Entries {
		t.Fatal("blocklist entry count differs")
	}
	for _, word := range entries {
		if _, err := passwordForCreation(word, Profile{Username: "review_user"}); err == nil {
			t.Fatal("an imported common password was accepted")
		}
	}
	for _, value := range []string{"AAAAAAAAAAAAAAA", "111111111111111", strings.Repeat(" ", 20), "Password1234567890"} {
		if _, err := passwordForCreation(value, Profile{Username: "review_user"}); err == nil {
			t.Fatal("predictable or case-variant password was accepted")
		}
	}
}

type recordedEvent struct {
	event   Event
	outcome Outcome
}
type eventRecorder struct{ events []recordedEvent }

func (r *eventRecorder) ObserveAuth(event Event, outcome Outcome) {
	r.events = append(r.events, recordedEvent{event, outcome})
}

func TestHTTPBoundaryFailuresAreObserved(t *testing.T) {
	for _, tc := range []struct {
		path, method, body string
		want               Outcome
	}{
		{"/v1/sessions", "POST", `{"cidn":"secret-cidn","password":"secret-password","extra":true}`, OutcomeInvalid},
		{"/v1/me?token=secret-query", "GET", "", OutcomeInvalid},
		{"/v1/me", "GET", "", OutcomeUnauthorized},
	} {
		recorder := &eventRecorder{}
		service := New(nil, WithObserver(recorder))
		mux := http.NewServeMux()
		service.RegisterDevelopmentRoutes(mux)
		request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		request.RemoteAddr = "127.0.0.1:1234"
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if len(recorder.events) != 1 || recorder.events[0].outcome != tc.want {
			t.Fatal("early authentication failure was not observed")
		}
	}
}

type failedCleanupRepo struct {
	Repository
	cancel context.CancelFunc
}

func (r *failedCleanupRepo) Cleanup(context.Context) error {
	defer r.cancel()
	return errors.New("untrusted driver error password=never-log")
}

func TestCleanupCancellationDoesNotEmitMisleadingFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	recorder := &eventRecorder{}
	service := New(&failedCleanupRepo{cancel: cancel}, WithObserver(recorder))
	service.RunCleanup(ctx)
	if len(recorder.events) != 0 {
		t.Fatal("shutdown cancellation emitted a security failure")
	}
}

type cleanupFailureRepo struct{ Repository }

func (*cleanupFailureRepo) Cleanup(context.Context) error {
	return errors.New("password=untrusted-driver-error")
}

type cancelingObserver struct {
	eventRecorder
	cancel context.CancelFunc
}

func (o *cancelingObserver) ObserveAuth(event Event, outcome Outcome) {
	o.eventRecorder.ObserveAuth(event, outcome)
	o.cancel()
}
func TestCleanupFailureIsObservedWithoutDriverDetails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observer := &cancelingObserver{cancel: cancel}
	New(&cleanupFailureRepo{}, WithObserver(observer)).RunCleanup(ctx)
	if len(observer.events) != 1 || observer.events[0] != (recordedEvent{EventCleanup, OutcomeUnavailable}) {
		t.Fatal("cleanup failure was not observed")
	}
}

func TestBlocklistUpdatesDoNotPreventExistingPasswordVerification(t *testing.T) {
	oldPassword := strings.Repeat("a", 15)
	stored := hashPassword(oldPassword)
	if !verifyPassword(oldPassword, stored) {
		t.Fatal("blocklist changes locked an existing account out")
	}
	if _, err := passwordForCreation(oldPassword, Profile{Username: "alice"}); err == nil {
		t.Fatal("new weak password was accepted")
	}
}
