package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
)

func TestTelemetryCLIConsentAndNoInventory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	run := func(args ...string) error { return runBundledContent(append([]string{"telemetry"}, args...)) }
	if err := run("record", "apps/ryoni"); err != nil || installcounts.Enabled() {
		t.Fatal(err)
	}
	if err := run("enable"); err != nil || !installcounts.Enabled() {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(installcounts.LogPath())
	if err != nil || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatal("backfilled installs", err)
	}
	for _, value := range []string{"apps/mine", "failures/ryoni/abort", "apps/ryoni/path", "tools/ryoni"} {
		if run("record", value) == nil {
			t.Fatal("accepted", value)
		}
	}
	if err := run("record", "apps/ryoni"); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(installcounts.LogPath())
	if strings.Count(string(raw), "apps/ryoni") != 1 {
		t.Fatal("fresh install missing")
	}
	if err := run("disable"); err != nil || installcounts.Enabled() {
		t.Fatal(err)
	}
	if _, err := os.Stat(installcounts.LogPath()); !os.IsNotExist(err) {
		t.Fatal("disable left a log")
	}
}

func TestReviewIsPrivateBoundedAndExpires(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	if saveFailure("ryoni", "abort /home/me") == nil {
		t.Fatal("free text accepted")
	}
	if err := saveFailure("ryoni", "abort"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(latestPath())
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private file required")
	}
	if app, reason, ok := readFailure(); !ok || app != "ryoni" || reason != "abort" {
		t.Fatal(app, reason, ok)
	}
	past := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(latestPath(), past, past); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := readFailure(); ok {
		t.Fatal("stale report")
	}
	if err := os.Symlink("/dev/null", latestPath()); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := readFailure(); ok {
		t.Fatal("followed symlink")
	}
}

func TestOnlyShareButtonAuthorizesSubmission(t *testing.T) {
	for _, tc := range []struct {
		out          string
		code         int
		share, issue bool
	}{
		{"", 0, false, false}, {"Cancel\n", 1, false, false}, {issueButton + "\n", 1, false, true},
		{shareButton + "\n", 1, true, false}, {shareButton, -1, false, false}, {shareButton, 127, false, false},
		{issueButton + "\n" + shareButton, 1, false, false},
	} {
		if share, issue := reviewDecision(tc.out, tc.code); share != tc.share || issue != tc.issue {
			t.Fatal(tc)
		}
	}
}
