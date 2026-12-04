//go:build integration

package integration

import (
	"connect.local/api/src/accounts"
	accountspg "connect.local/api/src/accounts/postgres"
	"context"
	"database/sql"
	"testing"
)

func testPushRegistration(t *testing.T, db *sql.DB) {
	api := newAccountAPI(t, db)
	session := api.register(t, "push_owner")
	address := "synthetic-registration-address-for-integration"
	api.call(t, "PUT", "/v1/me/push-token", map[string]string{"token": address}, "", 401, nil)
	api.call(t, "PUT", "/v1/me/push-token", map[string]string{"token": "short"}, session.Token, 400, nil)
	api.call(t, "PUT", "/v1/me/push-token", map[string]string{"token": address}, session.Token, 204, nil)
	repo := accountspg.New(db)
	target, err := repo.PushTarget(context.Background(), session.Profile.CIDN)
	digest, _ := accounts.Digest(session.Token)
	if err != nil || target.Address != address || string(target.SessionTag[:]) != string(digest) {
		t.Fatal("push registration not session bound")
	}
	replacement := api.login(t, session.Profile.CIDN, testPassword)
	if _, err := repo.PushTarget(context.Background(), session.Profile.CIDN); err == nil {
		t.Fatal("revoked registration still eligible")
	}
	api.call(t, "PUT", "/v1/me/push-token", map[string]string{"token": address}, session.Token, 401, nil)
	api.call(t, "PUT", "/v1/me/push-token", map[string]string{"token": address}, replacement.Token, 204, nil)
	api.call(t, "DELETE", "/v1/me/push-token", nil, replacement.Token, 204, nil)
	if _, err := repo.PushTarget(context.Background(), session.Profile.CIDN); err == nil {
		t.Fatal("unregistered address still eligible")
	}
}
