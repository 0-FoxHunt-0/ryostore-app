package installcounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func isolated(t *testing.T, send transport) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	old := client.Transport
	client.Transport = send
	t.Cleanup(func() { client.Transport = old })
}

func set(t *testing.T, on bool) {
	t.Helper()
	if err := SetEnabled(on); err != nil {
		t.Fatal(err)
	}
	if Enabled() != on {
		t.Fatalf("expected opt-in %t", on)
	}
}

func logItems(t *testing.T) []entry {
	t.Helper()
	items, err := loadLog(time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func due(t *testing.T) report {
	t.Helper()
	Record("subshells", "iris")
	items := logItems(t)
	if len(items) != 1 {
		t.Fatalf("queued %d items", len(items))
	}
	items[0].Queued = time.Now().UTC().Add(-3 * time.Hour)
	items[0].After = items[0].Queued.Add(2 * time.Hour)
	if err := saveLog(items); err != nil {
		t.Fatal(err)
	}
	return items[0].Report
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestDisabledMeansNoNetworkNoLogAndNoBackfill(t *testing.T) {
	isolated(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	Record("subshells", "iris")
	if totals, err := Sync(t.Context()); err != nil || totals != nil || Available() != nil {
		t.Fatal(totals, err)
	}
	if _, err := os.Stat(dir()); !os.IsNotExist(err) {
		t.Fatal("created state while disabled")
	}
	set(t, true)
	for _, bad := range []string{"", "A", "../file", "x?y", "profile/photo", "my history", "https://store", "a\nb", strings.Repeat("x", 129)} {
		Record("subshells", bad)
	}
	Record("apps", "iris")
	if len(logItems(t)) != 0 {
		t.Fatal("backfill or invalid item")
	}
	pending := due(t)
	set(t, true)
	if logItems(t)[0].Report != pending {
		t.Fatal("idempotent opt-in erased pending report")
	}
	if err := save(file("totals.json"), []byte(`{"subshells/iris":15}`)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"enabled", "log.json", "totals.json"} {
		fi, err := os.Stat(file(name))
		if err != nil || fi.Mode().Perm() != 0600 {
			t.Fatalf("non-private file %s", name)
		}
	}
	set(t, false)
	for _, name := range []string{"enabled", "log.json", "totals.json"} {
		if _, err := os.Stat(file(name)); !os.IsNotExist(err) {
			t.Errorf("retained %s", name)
		}
	}
	set(t, true)
	if len(logItems(t)) != 0 || Available() != nil {
		t.Fatal("opt-out retained private data")
	}
}

func TestQueueIsLocalDelayedAndBounded(t *testing.T) {
	var get int
	isolated(t, func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != endpoint {
			t.Fatal("unexpected upload")
		}
		get++
		return response(200, `{"subshells/iris":10}`), nil
	})
	set(t, true)
	for range logLimit + 1 {
		Record("fastfetch", "nord")
	}
	if get != 0 {
		t.Fatal("record used the network")
	}
	items := logItems(t)
	if len(items) != logLimit {
		t.Fatalf("want capped log, got %d", len(items))
	}
	events := map[string]bool{}
	for _, e := range items {
		wait := e.After.Sub(e.Queued)
		if events[e.Report.Event] || wait < time.Hour || wait > 6*time.Hour || e.Status != "pending" {
			t.Fatal("invalid delay or reused code")
		}
		events[e.Report.Event] = true
	}
	items[0].Queued = items[0].Queued.Add(-8 * 24 * time.Hour)
	items[0].After = items[0].After.Add(-8 * 24 * time.Hour)
	items[1].Report.Item = "subshells/../custom"
	items[2].Report.Event = "unexpected"
	if err := saveLog(items); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := Sync(t.Context())
		if err != nil || got["subshells/iris"] != 10 {
			t.Fatal(got, err)
		}
	}
	if get != 1 || len(logItems(t)) != logLimit-3 {
		t.Fatal("cache missed or invalid events retained")
	}
}

func TestRetriesReuseCodeAndSendOnlyTwoFields(t *testing.T) {
	var attempts int
	var want report
	isolated(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != endpoint || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.UserAgent() != "Ryostore" {
			t.Fatal("unexpected URL or identity")
		}
		if req.Method == "GET" {
			return response(200, "{}"), nil
		}
		if req.Method != "POST" || req.Header.Get("Content-Type") != "application/json" {
			t.Fatal(req.Method)
		}
		raw, err := io.ReadAll(req.Body)
		expected, _ := json.Marshal(map[string]string{"item": want.Item, "event": want.Event})
		var actual map[string]string
		if err != nil || json.Unmarshal(raw, &actual) != nil || len(actual) != 2 || actual["item"] != want.Item || actual["event"] != want.Event || len(raw) != len(expected) {
			t.Fatalf("unexpected payload %q", raw)
		}
		attempts++
		if attempts == 1 {
			return nil, io.ErrUnexpectedEOF
		}
		if attempts == 2 {
			return response(429, ""), nil
		}
		return response(204, ""), nil
	})
	set(t, true)
	want = due(t)
	for i := range 4 {
		_, err := Sync(t.Context())
		if (i < 2) != (err != nil) {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	if attempts != 3 || logItems(t)[0].Status != "sent" {
		t.Fatal("failed to acknowledge")
	}
}

func TestStopCancelsActiveReportAndCannotRestoreIt(t *testing.T) {
	start := make(chan struct{})
	isolated(t, func(req *http.Request) (*http.Response, error) {
		close(start)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	set(t, true)
	due(t)
	done := make(chan error, 1)
	go func() { _, err := Sync(t.Context()); done <- err }()
	select {
	case <-start:
	case <-time.After(3 * time.Second):
		t.Fatal("sync did not start")
	}
	set(t, false)
	set(t, true)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("opt-out failed to cancel")
	}
	if len(logItems(t)) != 0 || Available() != nil {
		t.Fatal("old state returned")
	}
}

func TestMalformedOrRedirectedResponseCannotReplaceTotals(t *testing.T) {
	var reply *http.Response
	isolated(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != endpoint {
			t.Fatal("followed redirect")
		}
		return reply, nil
	})
	set(t, true)
	if err := save(file("totals.json"), []byte(`{"subshells/iris":5}`)); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(file("totals.json"), old, old); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"null", "[]", `{"apps/firefox":15}`, `{"subshells/iris":1}`, `{"subshells/iris":12}`, strings.Repeat(" ", totalsLimit) + "{}", "redirect"} {
		reply = response(200, body)
		if body == "redirect" {
			reply.StatusCode = 307
			reply.Header = http.Header{"Location": []string{"https://example.invalid"}}
		}
		totals, err := Sync(t.Context())
		if err == nil || totals["subshells/iris"] != 5 || Available()["subshells/iris"] != 5 {
			t.Fatal("bad cache fallback")
		}
	}
}

func TestNeverTrustRedirectedConsentFiles(t *testing.T) {
	isolated(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	destination := filepath.Join(t.TempDir(), "consent")
	if err := os.WriteFile(destination, []byte("yes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(destination, file("enabled")); err != nil {
		t.Fatal(err)
	}
	if Enabled() {
		t.Fatal("symlink granted consent")
	}
	set(t, true)
	set(t, false)
	if _, err := os.Stat(destination); err != nil {
		t.Fatal("overwrote external file")
	}
}

func TestOptOutWaitsForLocalLogWrite(t *testing.T) {
	isolated(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	set(t, true)
	busy := make(chan struct{})
	released := make(chan error, 1)
	done := make(chan error, 1)
	go func() {
		released <- locked(func() error {
			close(busy)
			time.Sleep(50 * time.Millisecond)
			return saveLog([]entry{})
		})
	}()
	<-busy
	go func() { done <- SetEnabled(false) }()
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || Enabled() {
		t.Fatalf("opt-out lost to the writer: %v", err)
	}
	if _, err := os.Stat(LogPath()); !os.IsNotExist(err) {
		t.Fatal("writer restored the log")
	}
}

func TestPreviewNeverUsesExistingConsent(t *testing.T) {
	isolated(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	set(t, true)
	t.Setenv("RYOSTORE_APP_PREVIEW", "1")
	if Enabled() || SetEnabled(true) == nil {
		t.Fatal("preview used existing consent")
	}
	Record("subshells", "iris")
	if got, err := Sync(t.Context()); err != nil || got != nil || len(logItems(t)) != 0 {
		t.Fatal("preview accessed reports")
	}
}
