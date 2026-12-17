package desktopcatalog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The installer's progress lines are told as they come and never end up in the
// message of an install that failed.
func TestHelperProgressIsToldAndKeptOutOfErrors(t *testing.T) {
	helper := filepath.Join(t.TempDir(), "helper")
	script := "#!/bin/sh\necho 'RYOSTORE-PROGRESS download 5 10' >&2\nprintf 'RYOSTORE-PROG' >&2\nprintf 'RESS apply 0 0\\n' >&2\necho 'RYOSTORE-PROGRESS nonsense' >&2\necho 'ryostore: no room left' >&2\necho 'RYOSTORE-PROGRESS apply 1 1' >&2\nexit 1\n"
	if err := os.WriteFile(helper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOSTORE_CONTENT_HELPER", helper)
	var got []Progress
	ctx := WithProgress(context.Background(), func(p Progress) { got = append(got, p) })
	err := runContentHelper(ctx, "install")
	if err == nil || strings.Contains(err.Error(), "PROGRESS") || err.Error() != "no room left" {
		t.Errorf("the install failed with %v", err)
	}
	if want := []Progress{{"download", 5, 10}, {"apply", 0, 0}, {"apply", 1, 1}}; !slices.Equal(got, want) {
		t.Errorf("told %v, want %v", got, want)
	}
}

func TestProgressFraction(t *testing.T) {
	last := -1.0
	for _, p := range []Progress{{"download", 0, 10}, {"download", 5, 10}, {"download", 10, 10}, {"extract", 1, 2}, {"verify", 2, 2}, {"apply", 0, 1}} {
		f := p.Fraction()
		if f <= last || f > 1 {
			t.Errorf("%v is at %v after %v", p, f, last)
		}
		last = f
	}
	if f := (Progress{Stage: "download"}).Fraction(); f != -1 {
		t.Errorf("a download of unknown size is at %v", f)
	}
}

// A download that stops moving ends the install instead of holding the queue,
// and a quiet step after the download is left alone. From the stall cancel in
// pull request 24 by 0-FoxHunt-0.
func TestAStalledDownloadStops(t *testing.T) {
	defer func(limit time.Duration) { stallLimit = limit }(stallLimit)
	stallLimit = 200 * time.Millisecond
	helper := filepath.Join(t.TempDir(), "helper")
	t.Setenv("RYOSTORE_CONTENT_HELPER", helper)
	run := func(script string) (time.Duration, error) {
		if err := os.WriteFile(helper, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		err := runContentHelper(context.Background(), "install")
		return time.Since(start), err
	}
	if took, err := run("echo 'RYOSTORE-PROGRESS download 1 10' >&2\nexec sleep 30\n"); !errors.Is(err, errStalled) || took > 10*time.Second {
		t.Errorf("a stuck download ended with %v after %v", err, took)
	}
	if _, err := run("echo 'RYOSTORE-PROGRESS download 10 10' >&2\necho 'RYOSTORE-PROGRESS apply 0 1' >&2\nsleep 1\n"); err != nil {
		t.Errorf("a quiet apply was stopped: %v", err)
	}
}
