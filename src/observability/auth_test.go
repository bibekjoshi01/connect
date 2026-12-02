package observability

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"connect.local/api/src/accounts"
)

func TestAuthMonitorCountsEveryFailureAndBoundsLogs(t *testing.T) {
	var logs bytes.Buffer
	metrics := &Metrics{}
	monitor := NewAuthMonitor(slog.New(slog.NewJSONHandler(&logs, nil)), metrics)
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	monitor.now = func() time.Time { return now }
	var workers sync.WaitGroup
	for i := 0; i < 50; i++ {
		workers.Add(1)
		go func() { defer workers.Done(); monitor.ObserveAuth(accounts.EventLogin, accounts.OutcomeUnauthorized) }()
	}
	workers.Wait()
	if metrics.auth[accounts.EventLogin][accounts.OutcomeUnauthorized].Load() != 50 || bytes.Count(logs.Bytes(), []byte("\n")) != 2 {
		t.Fatal("failures were lost or logs were unbounded")
	}
	now = now.Add(time.Minute)
	monitor.ObserveAuth(accounts.EventLogin, accounts.OutcomeUnauthorized)
	decoder := json.NewDecoder(&logs)
	bursts := 0
	for i := 0; i < 3; i++ {
		var record map[string]any
		if decoder.Decode(&record) != nil {
			t.Fatal("missing structured auth event")
		}
		for key := range record {
			switch key {
			case "time", "level", "msg", "event", "outcome", "suppressed", "count":
			default:
				t.Fatal("unexpected log attribute")
			}
		}
		if record["event"] != "login" || record["outcome"] != "unauthorized" {
			t.Fatal("wrong event classification")
		}
		if record["msg"] == "auth failure burst" {
			bursts++
			if record["count"] != float64(10) {
				t.Fatal("incorrect failure burst threshold")
			}
		}
		if i == 2 && record["suppressed"] != float64(49) {
			t.Fatal("missing burst count")
		}
	}
	if bursts != 1 {
		t.Fatal("missing or repeated burst warning")
	}
	var output bytes.Buffer
	metrics.Write(&output, sql.DBStats{})
	if !strings.Contains(output.String(), `connect_auth_events_total{event="login",outcome="unauthorized"} 51`) {
		t.Fatal("missing failed-login counter")
	}
}

func TestAuthMonitorRejectsUnknownLabelsAndDoesNotLogProfileReads(t *testing.T) {
	var logs bytes.Buffer
	metrics := &Metrics{}
	monitor := NewAuthMonitor(slog.New(slog.NewJSONHandler(&logs, nil)), metrics)
	monitor.ObserveAuth(accounts.Event(255), accounts.OutcomeSuccess)
	monitor.ObserveAuth(accounts.EventLogin, accounts.Outcome(255))
	monitor.ObserveAuth(accounts.EventSessionValidation, accounts.OutcomeSuccess)
	if logs.Len() != 0 || metrics.auth[accounts.EventSessionValidation][accounts.OutcomeSuccess].Load() != 1 {
		t.Fatal("unbounded event labels or profile-read logs")
	}
	monitor.ObserveAuth(accounts.EventPasswordChange, accounts.OutcomeSuccess)
	if !strings.Contains(logs.String(), `"event":"password_change"`) {
		t.Fatal("sensitive success was not logged")
	}
}
