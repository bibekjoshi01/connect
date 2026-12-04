// Package push sends bounded data-only FCM wakeups. Push is a hint, never call authority.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"

	"connect.local/api/src/accounts"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

var ErrUnavailable = errors.New("push unavailable")

type Sender struct {
	client   *http.Client
	endpoint string
	Observe  func(bool)
}

func New(ctx context.Context, project, path string) (*Sender, error) {
	if !regexp.MustCompile(`^[a-z][a-z0-9-]{4,62}$`).MatchString(project) {
		return nil, ErrUnavailable
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(raw) > 65536 {
		return nil, ErrUnavailable
	}
	// OAuth refreshes use the credential context, not an individual send's
	// context. Bound that HTTP client too, or a stuck token endpoint could pin
	// every worker even though the FCM request itself has a deadline.
	tokenClient := *oauth2.NewClient(ctx, nil)
	tokenClient.Timeout = 2 * time.Second
	tokenClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	credentialContext := context.WithValue(ctx, oauth2.HTTPClient, &tokenClient)
	credentials, err := google.CredentialsFromJSON(credentialContext, raw, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		return nil, ErrUnavailable
	}
	client := oauth2.NewClient(ctx, credentials.TokenSource)
	client.Timeout = 4 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Sender{client: client, endpoint: "https://fcm.googleapis.com/v1/projects/" + project + "/messages:send"}, nil
}
func (s *Sender) Send(ctx context.Context, to accounts.PushTarget, callID string, caller accounts.Profile, deadline time.Time, ended bool) error {
	ttl := int(time.Until(deadline).Seconds())
	if ttl < 1 {
		return nil
	}
	if ttl > 30 {
		ttl = 30
	}
	success := false
	defer func() {
		if s.Observe != nil {
			s.Observe(success)
		}
	}()
	kind := "incoming_call"
	if ended {
		kind = "call_ended"
	}
	data := map[string]string{"kind": kind, "call_id": callID, "cidn": caller.CIDN, "username": caller.Username, "deadline": deadline.UTC().Format(time.RFC3339)}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{"token": to.Address, "data": data, "android": map[string]any{"priority": "high", "ttl": strconv.Itoa(ttl) + "s", "collapse_key": callID}}})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrUnavailable
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return ErrUnavailable
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode != 200 {
		return ErrUnavailable
	}
	success = true
	return nil
}

type Dispatcher struct {
	Store  accounts.PushRepository
	Sender *Sender
}

func (d *Dispatcher) PushTarget(ctx context.Context, cidn string) (accounts.PushTarget, error) {
	return d.Store.PushTarget(ctx, cidn)
}
func (d *Dispatcher) Send(ctx context.Context, to accounts.PushTarget, id string, caller accounts.Profile, deadline time.Time, ended bool) error {
	return d.Sender.Send(ctx, to, id, caller, deadline, ended)
}
