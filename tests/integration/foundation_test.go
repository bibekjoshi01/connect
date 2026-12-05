//go:build integration

package integration

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"connect.local/api/src/config"
	"connect.local/api/src/database"
	"connect.local/api/src/httpserver"
	"connect.local/api/src/migrations"
)

func TestPostgresFoundation(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Path != "/connect_test" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") {
		t.Fatal("Use make integration with a dedicated local connect_test database")
	}
	if regular := os.Getenv("DATABASE_URL"); regular != "" {
		app, err := url.Parse(regular)
		if err != nil {
			t.Fatal("application database URL is invalid; no details printed")
		}
		testPort, appPort := u.Port(), app.Port()
		if testPort == "" {
			testPort = "5432"
		}
		if appPort == "" {
			appPort = "5432"
		}
		if app.Path == u.Path && appPort == testPort && (app.Hostname() == "localhost" || app.Hostname() == "127.0.0.1" || app.Hostname() == "::1") {
			t.Fatal("integration database must differ from the application database")
		}
	}
	cfg, err := config.Load(func(key string) string {
		if key == "DATABASE_URL" {
			return raw
		}
		if key == "APP_ENV" {
			return "test"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := database.WaitAvailable(ctx, db, cfg.DBConnectTimeout); err != nil {
		t.Fatal(err)
	}
	// Keep a session lock until this run finishes so two manual test invocations
	// cannot concurrently claim or clean the same database.
	guard, err := db.Conn(ctx)
	if err != nil {
		t.Fatal("reserve test database ownership")
	}
	defer guard.Close()
	var exclusive bool
	if err := guard.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(6302212099)`).Scan(&exclusive); err != nil || !exclusive {
		t.Fatal("another integration run owns this test database")
	}
	defer guard.ExecContext(ctx, `SELECT pg_advisory_unlock(6302212099)`)
	// The integration fixture must never claim an existing application schema.
	// All mutations below are confined to this explicitly named, empty test DB.
	var occupied bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
      WHERE n.nspname <> 'information_schema' AND n.nspname !~ '^pg_'
    ) OR EXISTS (
      SELECT 1 FROM pg_namespace WHERE nspname <> 'public'
      AND nspname <> 'information_schema' AND nspname !~ '^pg_'
    )`).Scan(&occupied); err != nil {
		t.Fatal("could not verify empty test database")
	}
	if occupied {
		t.Fatal("connect_test must be empty; existing objects were not changed")
	}
	if db.Stats().MaxOpenConnections != cfg.DBMaxOpen {
		t.Fatal("pool was not bounded")
	}
	if err := database.Ready(ctx, db, migrations.LatestVersion); err == nil {
		t.Fatal("unmigrated database reported ready")
	}
	provider, err := migrations.New(db)
	if err != nil {
		t.Fatal(err)
	}
	up, err := provider.Up(ctx)
	if err != nil || len(up) != int(migrations.LatestVersion) {
		t.Fatalf("fresh migration: count=%d error=%v", len(up), err)
	}
	up, err = provider.Up(ctx)
	if err != nil || len(up) != 0 {
		t.Fatalf("migration was not idempotent: count=%d error=%v", len(up), err)
	}
	if err := database.Ready(ctx, db, migrations.LatestVersion); err != nil {
		t.Fatal(err)
	}

	t.Run("readiness deadline and recovery", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, "LOCK TABLE public.goose_db_version IN ACCESS EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		blocked, stop := context.WithTimeout(ctx, 75*time.Millisecond)
		defer stop()
		start := time.Now()
		if err := database.Ready(blocked, db, migrations.LatestVersion); err == nil {
			t.Fatal("blocked readiness succeeded")
		}
		if time.Since(start) > time.Second {
			t.Fatal("readiness deadline was not enforced")
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if err := database.Ready(ctx, db, migrations.LatestVersion); err != nil {
			t.Fatal("readiness did not recover")
		}
	})

	t.Run("migration lock contention", func(t *testing.T) {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(4097083626)"); err != nil {
			t.Fatal(err)
		}
		defer conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock(4097083626)")
		locked, stop := context.WithTimeout(ctx, 100*time.Millisecond)
		defer stop()
		if _, err := provider.Down(locked); err == nil {
			t.Fatal("migration ignored advisory lock")
		}
		if err := database.Ready(ctx, db, migrations.LatestVersion); err != nil {
			t.Fatal("lock contention changed schema")
		}
	})

	t.Run("rollback protects application objects", func(t *testing.T) {

		if _, err := db.ExecContext(ctx, "CREATE TABLE connect.qa_guard (id integer)"); err != nil {
			t.Fatal(err)
		}
		if _, err := provider.Down(ctx); err != nil {
			t.Fatal("rollback additive empty push table", err)
		}
		if _, err := provider.Down(ctx); err == nil {
			t.Fatal("rollback deleted nonempty application namespace")
		}
		version, err := provider.GetDBVersion(ctx)
		if err != nil || version != 1 {
			t.Fatal("failed baseline rollback changed migration version")
		}
		if err := database.Ready(ctx, db, 1); err != nil {
			t.Fatal("failed rollback removed auth tables")
		}
		if _, err := db.ExecContext(ctx, "DROP TABLE connect.qa_guard"); err != nil {
			t.Fatal(err)
		}
		if _, err := provider.Up(ctx); err != nil {
			t.Fatal(err)
		}
	})

	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := database.Ready(ctx, db, migrations.LatestVersion); err == nil {
		t.Fatal("rolled-back database reported ready")
	}
	t.Run("old version one does not imply auth readiness", func(t *testing.T) {
		// Reproduce the old schema-only migration's version collision. The
		// consolidated file is a fresh baseline, never an automatic rebase.
		execSQL(t, db, `CREATE SCHEMA connect`)
		execSQL(t, db, `CREATE TABLE connect.legacy_guard (id integer PRIMARY KEY)`)
		execSQL(t, db, `INSERT INTO connect.legacy_guard VALUES(1)`)
		execSQL(t, db, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(1,true)`)
		if err := database.Ready(ctx, db, migrations.LatestVersion); err == nil {
			t.Fatal("legacy schema-only database reported auth readiness")
		}
		applied, err := provider.Up(ctx)
		if err == nil || len(applied) != 0 {
			t.Fatal("new migration must fail closed on a legacy schema without auth tables")
		}
		if countSQL(t, db, `SELECT count(*) FROM connect.legacy_guard`) != 1 {
			t.Fatal("existing data was changed")
		}
		// Remove only synthetic fixtures from this disposable test database.
		execSQL(t, db, `DROP TABLE connect.legacy_guard`)
		execSQL(t, db, `DROP SCHEMA connect RESTRICT`)
		execSQL(t, db, `DELETE FROM public.goose_db_version WHERE version_id=1`)
	})

	var workers sync.WaitGroup
	errors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			concurrent, err := migrations.New(db)
			if err == nil {
				_, err = concurrent.Up(ctx)
			}
			errors <- err
		}()
	}
	workers.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal("concurrent migration failed", err)
		}
	}
	if err := database.Ready(ctx, db, migrations.LatestVersion); err != nil {
		t.Fatal("reapplied schema was not ready")
	}

	srv := httpserver.New("unused", httpserver.Options{Ready: func(ctx context.Context) error { return database.Ready(ctx, db, migrations.LatestVersion) }, DatabaseStats: db.Stats})
	response := httptest.NewRecorder()
	srv.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if response.Code != http.StatusOK {
		t.Fatal("migrated service was not ready")
	}
	t.Run("built account process", func(t *testing.T) { testAccountProcess(t) })
	t.Run("push registration", func(t *testing.T) { testPushRegistration(t, db) })
	t.Run("account backend", func(t *testing.T) { testAccounts(t, db) })
	// Only successful runs clean up the objects this test created. Failed runs
	// retain their fixtures for inspection; never reset an existing schema.
	if !t.Failed() {
		resetAccounts(t, db)
		if _, err := provider.DownTo(ctx, 0); err != nil {
			t.Fatal("clean up test schema", err)
		}
		if _, err := db.ExecContext(ctx, `DROP TABLE public.goose_db_version`); err != nil {
			t.Fatal("clean up test migration history")
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	t.Run("account database outage", func(t *testing.T) { testAccountOutage(t, db) })
	response = httptest.NewRecorder()
	srv.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatal("closed database reported ready")
	}
	live := httptest.NewRecorder()
	srv.Handler.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if live.Code != http.StatusOK {
		t.Fatal("dependency outage broke liveness")
	}
}

func TestStartupDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg, err := config.Load(func(key string) string {
		if key == "DATABASE_URL" {
			return "postgres://local:unused@" + listener.Addr().String() + "/connect_test?sslmode=disable"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := database.WaitAvailable(ctx, db, 75*time.Millisecond); err == nil {
		t.Fatal("non-PostgreSQL listener passed startup")
	}
	if time.Since(start) > time.Second {
		t.Fatal("startup retry exceeded deadline")
	}
}
