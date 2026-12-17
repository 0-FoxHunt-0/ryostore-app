package storeorigin

import (
	"strings"
	"testing"
)

// tracks.json pins items to commits of the official catalogue. Those bases are
// official, so team trust and install counts still apply to pinned items.
func TestPinnedBasesAreOfficial(t *testing.T) {
	commit := strings.Repeat("ab", 20)
	pinned, ok := PinnedBase(commit)
	if !ok || pinned != repository+"/"+commit {
		t.Fatalf("pinned base %q, %v", pinned, ok)
	}
	for _, raw := range []string{pinned, pinned + "/", "https://raw.githubusercontent.com/ryoku-dev/RYOSTORE/" + commit} {
		if BaseURL(raw) != pinned || !IsPinnedURL(raw) || !IsOfficialURL(raw) {
			t.Errorf("%s: base %q, pinned %v, official %v", raw, BaseURL(raw), IsPinnedURL(raw), IsOfficialURL(raw))
		}
	}
	for _, raw := range []string{Base, UnstableBase, OldBase, repository + "/" + strings.ToUpper(commit),
		repository + "/" + commit[:39], repository + "-revamped/" + commit, "https://mirror.example/Ryoku-dev/ryostore/" + commit} {
		if IsPinnedURL(raw) {
			t.Errorf("%s counts as a pinned commit", raw)
		}
	}
	for _, commit := range []string{"", "main", strings.Repeat("g", 40), strings.Repeat("A", 40)} {
		if _, ok := PinnedBase(commit); ok {
			t.Errorf("commit %q accepted", commit)
		}
	}
	if IsOfficialURL("https://mirror.example/Ryoku-dev/ryostore/" + commit) {
		t.Error("a mirror's commit path is official")
	}
}
