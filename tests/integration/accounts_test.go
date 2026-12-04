//go:build integration

package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connect.local/api/src/accounts"
	accountspg "connect.local/api/src/accounts/postgres"
	"connect.local/api/src/httpserver"
	"connect.local/api/src/migrations"
	"connect.local/api/src/observability"
	"github.com/google/uuid"
)

const testPassword = "a river beneath seven bright stars"
const changedPassword = "three distant mountains in winter"

type accountAPI struct {
	service *accounts.Service
	server  *httptest.Server
	db      *sql.DB
	logs    *bytes.Buffer
}

func resetAccounts(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`TRUNCATE connect.sessions,connect.recovery_codes,connect.auth_limits,connect.accounts CASCADE`); err != nil {
		t.Fatal("reset isolated account test data", err)
	}
}
func newAccountAPI(t *testing.T, db *sql.DB) *accountAPI {
	t.Helper()
	resetAccounts(t, db)
	logs := &bytes.Buffer{}
	metrics := &observability.Metrics{}
	monitor := observability.NewAuthMonitor(slog.New(slog.NewJSONHandler(logs, nil)), metrics)
	service := accounts.New(accountspg.New(db), accounts.WithObserver(monitor))
	srv := httpserver.New("unused", httpserver.Options{RegisterRoutes: service.RegisterRoutes, Metrics: metrics})
	server := httptest.NewTLSServer(srv.Handler)
	t.Cleanup(server.Close)
	return &accountAPI{service: service, server: server, db: db, logs: logs}
}
func (a *accountAPI) call(t *testing.T, method, path string, body any, token string, want int, target any) []byte {
	t.Helper()
	raw, _ := json.Marshal(body)
	request, err := http.NewRequest(method, a.server.URL+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := a.server.Client().Do(request)
	if err != nil {
		t.Fatal("verified HTTPS request failed", err)
	}
	defer response.Body.Close()
	if response.StatusCode != want {
		t.Fatalf("%s %s status=%d want=%d", method, path, response.StatusCode, want)
	}
	if strings.HasPrefix(path, "/v1/") && response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("missing cache policy")
	}
	raw, err = io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if target != nil && json.Unmarshal(raw, target) != nil {
		t.Fatal("invalid response shape")
	}
	return raw
}
func (a *accountAPI) register(t *testing.T, username string) accounts.Session {
	t.Helper()
	var result accounts.Session
	a.call(t, "POST", "/v1/accounts", map[string]string{"username": username, "password": testPassword}, "", 201, &result)
	return result
}
func (a *accountAPI) login(t *testing.T, cidn, password string) accounts.Session {
	t.Helper()
	var result accounts.Session
	a.call(t, "POST", "/v1/sessions", map[string]string{"cidn": cidn, "password": password}, "", 200, &result)
	return result
}
func execSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal("isolated test SQL failed", err)
	}
}
func countSQL(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
func assertCodes(t *testing.T, codes []string) {
	t.Helper()
	seen := map[string]bool{}
	if len(codes) != 10 {
		t.Fatal("expected ten recovery codes")
	}
	for _, code := range codes {
		if _, err := accounts.RecoveryDigest(code); err != nil || seen[code] {
			t.Fatal("invalid/repeated recovery code")
		}
		seen[code] = true
	}
}
func testAccounts(t *testing.T, db *sql.DB) {
	t.Run("registration profile and identifier constraints", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "Alice_7")
		if s.Profile.Username != "alice_7" || !accounts.ValidCIDN(s.Profile.CIDN) || uuid.Validate(s.Profile.AccountID) != nil {
			t.Fatal("bad profile")
		}
		if _, err := accounts.DecodeValue(s.Token); err != nil {
			t.Fatal("bad token")
		}
		assertCodes(t, s.RecoveryCodes)
		var profile accounts.Profile
		raw := a.call(t, "GET", "/v1/me", nil, s.Token, 200, &profile)
		if profile != s.Profile || bytes.Contains(raw, []byte("recovery")) || bytes.Contains(raw, []byte("password")) {
			t.Fatal("profile exposed credentials")
		}
		var salt, hash []byte
		if err := db.QueryRow(`SELECT password_salt,password_hash FROM connect.accounts WHERE id=$1`, s.Profile.AccountID).Scan(&salt, &hash); err != nil || len(salt) != 16 || len(hash) != 32 || bytes.Contains(hash, []byte(testPassword)) {
			t.Fatal("bad password storage")
		}
		if countSQL(t, db, `SELECT count(*) FROM connect.recovery_codes WHERE account_id=$1`, s.Profile.AccountID) != 10 {
			t.Fatal("codes not stored")
		}
		var hours float64
		if err := db.QueryRow(`SELECT extract(epoch FROM expires_at-issued_at)/3600 FROM connect.sessions`).Scan(&hours); err != nil || hours != 168 {
			t.Fatal("session not exactly seven days")
		}
		a.call(t, "POST", "/v1/accounts", map[string]string{"username": "ALICE_7", "password": testPassword}, "", 409, nil)
		execSQL(t, db, `INSERT INTO connect.accounts(id,username,cidn,password_salt,password_hash) SELECT $1,'leading_zero','0000123456',password_salt,password_hash FROM connect.accounts LIMIT 1`, uuid.NewString())
		leading := a.login(t, "0000123456", testPassword)
		if leading.Profile.CIDN != "0000123456" {
			t.Fatal("leading zeros lost")
		}
		if _, err := db.Exec(`UPDATE connect.accounts SET cidn='0123456789' WHERE id=$1`, s.Profile.AccountID); err == nil {
			t.Fatal("CIDN mutable")
		}
		if _, err := db.Exec(`UPDATE connect.accounts SET id=$2 WHERE id=$1`, s.Profile.AccountID, uuid.NewString()); err == nil {
			t.Fatal("account ID mutable")
		}
		for digit := '0'; digit <= '9'; digit++ {
			if _, err := db.Exec(`INSERT INTO connect.accounts(id,username,cidn,password_salt,password_hash) SELECT $1,'repeated_test',$2,password_salt,password_hash FROM connect.accounts LIMIT 1`, uuid.NewString(), strings.Repeat(string(digit), 10)); err == nil {
				t.Fatal("DB accepted repeated CIDN")
			}
		}
		if _, err := db.Exec(`INSERT INTO connect.accounts(id,username,cidn,password_salt,password_hash) SELECT $1,'duplicate_test',cidn,password_salt,password_hash FROM connect.accounts LIMIT 1`, uuid.NewString()); err == nil {
			t.Fatal("DB accepted duplicate CIDN")
		}
		if _, err := db.Exec(`INSERT INTO connect.sessions(digest,account_id,device_id,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '1 hour')`, make([]byte, 32), s.Profile.AccountID, uuid.NewString()); err == nil {
			t.Fatal("DB accepted two active sessions")
		}
		provider, _ := migrations.New(db)
		if _, err := provider.DownTo(context.Background(), 0); err == nil {
			t.Fatal("downgrade removed accounts")
		}
		if _, err := provider.Up(context.Background()); err != nil {
			t.Fatal("restore additive migrations", err)
		}
	})
	t.Run("login logout rename and hard expiry", func(t *testing.T) {
		a := newAccountAPI(t, db)
		first := a.register(t, "alice")
		other := a.register(t, "bob")
		wrong := a.call(t, "POST", "/v1/sessions", map[string]string{"cidn": first.Profile.CIDN, "password": "wrong"}, "", 401, nil)
		unknown := a.call(t, "POST", "/v1/sessions", map[string]string{"cidn": "9876543210", "password": "wrong"}, "", 401, nil)
		if !bytes.Equal(wrong, unknown) {
			t.Fatal("login enumerates accounts")
		}
		a.call(t, "POST", "/v1/sessions", map[string]string{"username": "alice", "password": testPassword}, "", 400, nil)
		a.call(t, "GET", "/v1/me", nil, first.Token, 200, nil)
		second := a.login(t, first.Profile.CIDN, testPassword)
		if second.Token == first.Token || len(second.RecoveryCodes) != 0 {
			t.Fatal("login reused/disclosed secrets")
		}
		a.call(t, "GET", "/v1/me", nil, first.Token, 401, nil)
		a.call(t, "GET", "/v1/me", nil, other.Token, 200, nil)
		a.call(t, "PATCH", "/v1/me", map[string]string{"username": "BOB"}, second.Token, 409, nil)
		var renamed accounts.Profile
		a.call(t, "PATCH", "/v1/me", map[string]string{"username": "Alice_New"}, second.Token, 200, &renamed)
		if renamed.Username != "alice_new" || renamed.CIDN != first.Profile.CIDN || renamed.AccountID != first.Profile.AccountID {
			t.Fatal("rename changed identity")
		}
		a.call(t, "PATCH", "/v1/me", map[string]string{"cidn": "0123456789"}, second.Token, 400, nil)
		before := second.ExpiresAt
		a.call(t, "GET", "/v1/me", nil, second.Token, 200, nil)
		digest, _ := accounts.Digest(second.Token)
		var after time.Time
		if err := db.QueryRow(`SELECT expires_at FROM connect.sessions WHERE digest=$1`, digest).Scan(&after); err != nil || !before.Equal(after) {
			t.Fatal("profile extended session")
		}
		execSQL(t, db, `UPDATE connect.sessions SET issued_at=clock_timestamp()-interval '8 days',expires_at=clock_timestamp()-interval '1 day' WHERE digest=$1`, digest)
		a.call(t, "GET", "/v1/me", nil, second.Token, 401, nil)
		a.call(t, "PATCH", "/v1/me", map[string]string{"username": "expired"}, second.Token, 401, nil)
		a.call(t, "DELETE", "/v1/sessions/current", nil, second.Token, 401, nil)
		third := a.login(t, first.Profile.CIDN, testPassword)
		a.call(t, "DELETE", "/v1/sessions/current", nil, third.Token, 204, nil)
		a.call(t, "GET", "/v1/me", nil, third.Token, 401, nil)
		a.call(t, "GET", "/v1/me", nil, other.Token, 200, nil)
	})
	t.Run("code only recovery and replay", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		other := a.register(t, "bob")
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": s.RecoveryCodes[0], "new_password": "short"}, "", 400, nil)
		a.call(t, "GET", "/v1/me", nil, s.Token, 200, nil)
		var recovered accounts.Recovery
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": strings.ToUpper(s.RecoveryCodes[0]), "new_password": changedPassword}, "", 200, &recovered)
		if recovered.CIDN != s.Profile.CIDN {
			t.Fatal("CIDN not recovered")
		}
		assertCodes(t, recovered.RecoveryCodes)
		a.call(t, "GET", "/v1/me", nil, s.Token, 401, nil)
		a.call(t, "GET", "/v1/me", nil, other.Token, 200, nil)
		for _, code := range s.RecoveryCodes[:2] {
			a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": code, "new_password": testPassword}, "", 401, nil)
		}
		a.call(t, "POST", "/v1/sessions", map[string]string{"cidn": s.Profile.CIDN, "password": testPassword}, "", 401, nil)
		active := a.login(t, recovered.CIDN, changedPassword)
		if active.Profile != s.Profile {
			t.Fatal("recovery changed identity")
		}
		// New replacement codes can authorize the next recovery without knowing CIDN.
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": recovered.RecoveryCodes[0], "new_password": testPassword}, "", 200, nil)
		a.call(t, "GET", "/v1/me", nil, active.Token, 401, nil)
	})
	t.Run("password change and code replacement require current authority", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		a.call(t, "POST", "/v1/me/password", map[string]string{"current_password": "wrong", "new_password": changedPassword}, s.Token, 401, nil)
		a.call(t, "POST", "/v1/me/recovery-codes", map[string]string{"current_password": "wrong"}, s.Token, 401, nil)
		a.call(t, "POST", "/v1/me/password", map[string]string{"current_password": testPassword, "new_password": changedPassword}, s.Token, 204, nil)
		a.call(t, "GET", "/v1/me", nil, s.Token, 401, nil)
		a.call(t, "POST", "/v1/sessions", map[string]string{"cidn": s.Profile.CIDN, "password": testPassword}, "", 401, nil)
		active := a.login(t, s.Profile.CIDN, changedPassword)
		if countSQL(t, db, `SELECT count(*) FROM connect.recovery_codes WHERE account_id=$1`, s.Profile.AccountID) != 10 {
			t.Fatal("password change removed codes")
		}
		var result struct {
			Codes []string `json:"recovery_codes"`
		}
		a.call(t, "POST", "/v1/me/recovery-codes", map[string]string{"current_password": changedPassword}, active.Token, 200, &result)
		assertCodes(t, result.Codes)
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": s.RecoveryCodes[0], "new_password": testPassword}, "", 401, nil)
		a.call(t, "GET", "/v1/me", nil, active.Token, 200, nil)
		a.call(t, "POST", "/v1/me/recovery-codes", map[string]string{"current_password": changedPassword}, s.Token, 401, nil)
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": result.Codes[0], "new_password": testPassword}, "", 200, nil)
	})
	t.Run("concurrent login and stale credential rejection", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		repo := accountspg.New(db)
		stale, err := repo.Credentials(context.Background(), s.Profile.CIDN)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		results := make(chan accounts.Session, 2)
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				result, err := a.service.Login(context.Background(), s.Profile.CIDN, testPassword, "127.0.0.1")
				results <- result
				errs <- err
			}()
		}
		wg.Wait()
		close(results)
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal("concurrent login failed", err)
			}
		}
		live := 0
		var current accounts.Session
		for session := range results {
			if _, err := a.service.Profile(context.Background(), session.Token); err == nil {
				live++
				current = session
			}
		}
		if live != 1 {
			t.Fatal("concurrent login left multiple/no active sessions")
		}
		if err := a.service.ChangePassword(context.Background(), current.Token, testPassword, changedPassword); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Login(context.Background(), stale, accounts.RandomValue(), uuid.NewString()); !errors.Is(err, accounts.ErrUnauthorized) {
			t.Fatal("stale password proof issued session")
		}
		tokenDigest, _ := accounts.Digest(current.Token)
		if err := repo.ReplaceCodes(context.Background(), tokenDigest, stale, nil); !errors.Is(err, accounts.ErrUnauthorized) {
			t.Fatal("revoked session rotated codes")
		}
	})
	t.Run("concurrent code consumption and transaction rollback", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, code := range s.RecoveryCodes[:2] {
			wg.Add(1)
			go func(code string) {
				defer wg.Done()
				_, err := a.service.Recover(context.Background(), code, changedPassword)
				errs <- err
			}(code)
		}
		wg.Wait()
		close(errs)
		success, denied := 0, 0
		for err := range errs {
			if err == nil {
				success++
			} else if errors.Is(err, accounts.ErrUnauthorized) {
				denied++
			} else {
				t.Fatal(err)
			}
		}
		if success != 1 || denied != 1 {
			t.Fatal("two old codes recovered concurrently")
		}
		if countSQL(t, db, `SELECT count(*) FROM connect.recovery_codes`) != 10 || countSQL(t, db, `SELECT count(*) FROM connect.sessions WHERE revoked_at IS NULL`) != 0 {
			t.Fatal("partial recovery")
		}
		active := a.login(t, s.Profile.CIDN, changedPassword)
		repo := accountspg.New(db)
		credential, err := repo.Credentials(context.Background(), s.Profile.CIDN)
		if err != nil {
			t.Fatal(err)
		}
		digest, _ := accounts.Digest(active.Token)
		bad := [][]byte{make([]byte, 32), make([]byte, 32)}
		if err := repo.ReplaceCodes(context.Background(), digest, credential, bad); !errors.Is(err, accounts.ErrUnavailable) {
			t.Fatal("expected code insertion failure")
		}
		if countSQL(t, db, `SELECT count(*) FROM connect.recovery_codes`) != 10 {
			t.Fatal("failed code replacement removed codes")
		}
		if _, err := a.service.Profile(context.Background(), active.Token); err != nil {
			t.Fatal("failed operation revoked session")
		}
	})
	t.Run("blocked passwords cannot be introduced by signup change or recovery", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		weak := strings.Repeat("a", 15)
		a.call(t, "POST", "/v1/accounts", map[string]string{"username": "weak_repeat", "password": weak}, "", 400, nil)
		a.call(t, "POST", "/v1/me/password", map[string]string{"current_password": testPassword, "new_password": weak}, s.Token, 400, nil)
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": s.RecoveryCodes[0], "new_password": weak}, "", 400, nil)
		a.call(t, "GET", "/v1/me", nil, s.Token, 200, nil)
		if countSQL(t, db, `SELECT count(*) FROM connect.accounts`) != 1 {
			t.Fatal("weak signup created an account")
		}
		// Failed screening must not consume the recovery code or replace credentials.
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": s.RecoveryCodes[0], "new_password": changedPassword}, "", 200, nil)
		a.login(t, s.Profile.CIDN, changedPassword)
	})

	t.Run("login limits isolate sources and cannot be bypassed across replicas", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		replica := accounts.New(accountspg.New(db))
		otherMux := http.NewServeMux()
		replica.RegisterRoutes(otherMux)
		call := func(handler http.Handler, peer, password string, want int) {
			t.Helper()
			body, _ := json.Marshal(map[string]string{"cidn": s.Profile.CIDN, "password": password})
			r := httptest.NewRequest("POST", "https://connect.test/v1/sessions", bytes.NewReader(body))
			r.RemoteAddr = peer
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Forwarded-For", "203.0.113.77")
			r.Header.Set("X-Real-IP", "203.0.113.77")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("login status = %d, want %d", w.Code, want)
			}
		}
		for i := 0; i < 10; i++ {
			call(a.server.Config.Handler, "192.0.2.8:1234", "wrong", 401)
		}
		call(otherMux, "[::ffff:192.0.2.8]:4321", testPassword, 429)
		// Correct credentials remain usable from a different direct connection source.
		call(a.server.Config.Handler, "203.0.113.77:5555", testPassword, 200)
		if _, err := a.service.Profile(context.Background(), s.Token); !errors.Is(err, accounts.ErrUnauthorized) {
			t.Fatal("successful owner login did not revoke the old session")
		}
		execSQL(t, db, `UPDATE connect.auth_limits SET expires_at=clock_timestamp()-interval '1 second'`)
		call(otherMux, "192.0.2.8:6789", testPassword, 200)
	})

	t.Run("auth events and metrics never expose credentials or identities", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		a.call(t, "POST", "/v1/sessions", map[string]string{"cidn": s.Profile.CIDN, "password": "wrong"}, "", 401, nil)
		first := a.login(t, s.Profile.CIDN, testPassword)
		a.call(t, "POST", "/v1/me/password", map[string]string{"current_password": testPassword, "new_password": changedPassword}, first.Token, 204, nil)
		second := a.login(t, s.Profile.CIDN, changedPassword)
		var rotated struct {
			Codes []string `json:"recovery_codes"`
		}
		a.call(t, "POST", "/v1/me/recovery-codes", map[string]string{"current_password": changedPassword}, second.Token, 200, &rotated)
		var recovered accounts.Recovery
		a.call(t, "POST", "/v1/recovery", map[string]string{"recovery_code": rotated.Codes[0], "new_password": testPassword}, "", 200, &recovered)
		third := a.login(t, s.Profile.CIDN, testPassword)
		a.call(t, "DELETE", "/v1/sessions/current", nil, third.Token, 204, nil)
		a.call(t, "GET", "/v1/me?secret=canary_query_value", nil, "", 400, nil)
		metrics := string(a.call(t, "GET", "/metrics", nil, "", 200, nil))
		for _, expected := range []string{
			`connect_auth_events_total{event="login",outcome="unauthorized"} 1`,
			`connect_auth_events_total{event="login",outcome="success"} 3`,
			`connect_auth_events_total{event="password_change",outcome="success"} 1`,
			`connect_auth_events_total{event="code_rotation",outcome="success"} 1`,
			`connect_auth_events_total{event="recovery",outcome="success"} 1`,
			`connect_auth_events_total{event="session_revocation",outcome="success"} 6`,
		} {
			if !strings.Contains(metrics, expected) {
				t.Fatal("missing auth metric: " + expected)
			}
		}
		for _, event := range []string{"registration", "login", "password_change", "code_rotation", "recovery", "logout", "session_revocation"} {
			if !strings.Contains(a.logs.String(), `"event":"`+event+`"`) {
				t.Fatal("missing security event: " + event)
			}
		}
		private := []string{s.Profile.CIDN, s.Profile.AccountID, s.Profile.Username, s.Token, first.Token, second.Token, third.Token, testPassword, changedPassword, "canary_query_value", "127.0.0.1"}
		private = append(private, s.RecoveryCodes...)
		private = append(private, rotated.Codes...)
		private = append(private, recovered.RecoveryCodes...)
		for _, value := range private {
			if strings.Contains(a.logs.String(), value) || strings.Contains(metrics, value) {
				t.Fatal("security monitoring exposed private request data")
			}
		}
	})

	t.Run("shared throttles capacity cleanup and deadlines", func(t *testing.T) {
		a := newAccountAPI(t, db)
		s := a.register(t, "alice")
		repo := accountspg.New(db)
		digest := make([]byte, 32)
		for i := 0; i < 10; i++ {
			if err := repo.Admit(context.Background(), digest, 10); err != nil {
				t.Fatal(err)
			}
		}
		if err := accountspg.New(db).Admit(context.Background(), digest, 10); !errors.Is(err, accounts.ErrLimited) {
			t.Fatal("cross-instance throttle bypass")
		}
		execSQL(t, db, `UPDATE connect.auth_limits SET expires_at=clock_timestamp()-interval '1 second'`)
		if err := repo.Admit(context.Background(), digest, 10); err != nil {
			t.Fatal("window did not expire")
		}
		execSQL(t, db, `INSERT INTO connect.auth_limits(digest,attempts,expires_at) SELECT decode(lpad(to_hex(i),64,'0'),'hex'),1,clock_timestamp()+interval '1 minute' FROM generate_series(1,9999) AS i`)
		if err := repo.Admit(context.Background(), bytes.Repeat([]byte{255}, 32), 10); !errors.Is(err, accounts.ErrLimited) {
			t.Fatal("bucket capacity unbounded")
		}
		if err := repo.Admit(context.Background(), digest, 10); err != nil {
			t.Fatal("existing bucket denied at capacity")
		}
		execSQL(t, db, `UPDATE connect.auth_limits SET expires_at=clock_timestamp()-interval '1 second'`)
		execSQL(t, db, `UPDATE connect.sessions SET revoked_at=clock_timestamp()`)
		if err := repo.Cleanup(context.Background()); err != nil {
			t.Fatal(err)
		}
		if countSQL(t, db, `SELECT count(*) FROM connect.auth_limits`) != 9000 || countSQL(t, db, `SELECT count(*) FROM connect.sessions`) != 0 {
			t.Fatal("cleanup not bounded")
		}
		if countSQL(t, db, `SELECT count(*) FROM connect.accounts`) != 1 {
			t.Fatal("cleanup removed identity")
		}
		active := a.login(t, s.Profile.CIDN, testPassword)
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec(`SELECT id FROM connect.accounts WHERE id=$1 FOR UPDATE`, s.Profile.AccountID); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		if _, err := repo.Rename(ctx, mustDigest(t, active.Token), "blocked"); !errors.Is(err, accounts.ErrUnavailable) || time.Since(start) > time.Second {
			t.Fatal("database deadline not enforced")
		}
	})
	t.Run("unknown routes and invalid requests", func(t *testing.T) {
		a := newAccountAPI(t, db)
		a.call(t, "POST", "/v1/unknown", map[string]string{"username": "alice"}, "", 404, nil)
		a.call(t, "PUT", "/v1/me", nil, "", 405, nil)
		a.call(t, "POST", "/v1/sessions?token=ignored", map[string]string{}, "", 400, nil)
		a.call(t, "POST", "/v1/accounts", map[string]string{"username": "alice", "password": "passwordpassword"}, "", 400, nil)
		a.call(t, "POST", "/v1/accounts", map[string]string{"username": "alice", "password": "short"}, "", 400, nil)
	})
}
func mustDigest(t *testing.T, token string) []byte {
	t.Helper()
	digest, err := accounts.Digest(token)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
func testAccountOutage(t *testing.T, db *sql.DB) {
	service := accounts.New(accountspg.New(db))
	if _, err := service.Register(context.Background(), "unavailable", testPassword); !errors.Is(err, accounts.ErrUnavailable) {
		t.Fatal("outage allowed registration")
	}
	if _, err := service.Login(context.Background(), "0123456789", testPassword, "127.0.0.1"); !errors.Is(err, accounts.ErrUnavailable) {
		t.Fatal("outage allowed login")
	}
	if _, err := service.Profile(context.Background(), accounts.RandomValue()); !errors.Is(err, accounts.ErrUnavailable) {
		t.Fatal("outage allowed profile")
	}
	if _, err := service.Recover(context.Background(), strings.Repeat("ab", 16), testPassword); !errors.Is(err, accounts.ErrUnavailable) {
		t.Fatal("outage allowed recovery")
	}
}
