package desktopcatalog

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
