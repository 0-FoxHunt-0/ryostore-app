package updater

import (
	"os"
	"path/filepath"
	"testing"
)

// the machine running the tests may follow any channel
func init() { channelBranch = func() string { return "" } }

// The machine's Ryoku channel chooses the release stream, so a build the
// release train promotes from unstable-dev to main follows main on a stable
// machine. Without an answer the branch the build was made from decides.
func TestTheChannelChoosesTheBranch(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	ryoku := func(script string) {
		if err := os.WriteFile(filepath.Join(bin, "ryoku"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for script, want := range map[string]string{
		`echo '{"channel":"stable","stable":true}'`:                             "main",
		`echo '{"channel":"unstable-dev","display":"unstable","stable":false}'`: UnstableBranch,
		`echo '{"channel":"","stable":false}'`:                                  "",
		`echo 'unknown command' >&2; exit 1`:                                    "",
		`echo 'not json'`:                                                       "",
	} {
		ryoku(script)
		if got := readChannelBranch(); got != want {
			t.Errorf("%s: %q, want %q", script, got, want)
		}
	}
	os.Remove(filepath.Join(bin, "ryoku"))
	if got := readChannelBranch(); got != "" {
		t.Errorf("without ryoku: %q", got)
	}

	defer func() { channelBranch = func() string { return "" } }()
	for _, tc := range []struct{ channel, built, want string }{
		{"main", UnstableBranch, "main"},
		{UnstableBranch, "main", UnstableBranch},
		{"", UnstableBranch, UnstableBranch},
		{"", "main", "main"},
	} {
		channelBranch = func() string { return tc.channel }
		if got := (Config{Branch: tc.built}).branch(); got != tc.want {
			t.Errorf("channel %q, built from %q: follows %q, want %q", tc.channel, tc.built, got, tc.want)
		}
	}
}
