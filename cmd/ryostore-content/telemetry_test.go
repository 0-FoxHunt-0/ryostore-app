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
	review, err := openReview()
	if err != nil || review.app != "ryoni" || review.reason != "abort" {
		t.Fatal("unexpected review", err)
	}
	review.file.Close()
	past := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(latestPath(), past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := openReview(); err == nil {
		t.Fatal("stale report")
	}
	if err := os.Symlink("/dev/null", latestPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := openReview(); err == nil {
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

func TestReviewKeepsANewerIdenticalFailureAndRejectsDuplicateReview(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	save := func() {
		t.Helper()
		if err := saveFailure("ryoni", "segfault"); err != nil {
			t.Fatal(err)
		}
	}
	save()
	first, err := openReview()
	if err != nil {
		t.Fatal(err)
	}
	defer first.file.Close()
	if duplicate, err := openReview(); err == nil || duplicate != nil {
		t.Fatal("same failure under review twice")
	}
	save()
	first.remove()
	next, err := openReview()
	if err != nil {
		t.Fatal("cleaning an old report erased the new one", err)
	}
	defer next.file.Close()
	if next.app != "ryoni" || next.reason != "segfault" {
		t.Fatal("wrong review")
	}
	next.remove()
	if _, err := os.Lstat(latestPath()); !os.IsNotExist(err) {
		t.Fatal("shared report still present")
	}
}
