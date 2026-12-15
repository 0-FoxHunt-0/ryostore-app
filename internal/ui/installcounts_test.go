package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

func TestInstallSharingIsAnExplicitChoice(t *testing.T) {
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	a := settingsFixture(t)
	w := newStoreWindow(a, image.Pt(1200, 2400))
	for _, text := range []string{"Share install counts", "Store and CLI", "item ID", "random one-use code", "1–6 hours", "No account", "deletes pending reports"} {
		if !strings.Contains(w.labels(), text) {
			t.Errorf("Settings does not mention %q", text)
		}
	}
	if installcounts.Enabled() || a.counts.enabled || a.counts.pending != nil {
		t.Fatal("opening Settings enabled reports")
	}
	if _, err := os.Stat(installcounts.LogPath()); !os.IsNotExist(err) {
		t.Fatal("opening Settings created a log")
	}
	var opened string
	startDetached = func(name string, args ...string) error {
		if name != "xdg-open" || len(args) != 1 {
			t.Fatal("unexpected command")
		}
		opened = args[0]
		return nil
	}
	w.click(t, "Share install counts")
	if !installcounts.Enabled() || !a.counts.enabled || a.counts.pending != nil {
		t.Fatal("consent was not saved locally")
	}
	w.click(t, "View log")
	if opened != installcounts.LogPath() || !filepath.IsAbs(opened) {
		t.Fatalf("opened %q", opened)
	}
	installcounts.Record("subshells", "iris")
	if err := os.Rename(opened, opened+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(opened+".moved", opened); err != nil {
		t.Fatal(err)
	}
	opened = ""
	w.click(t, "View log")
	if opened != "" {
		t.Fatal("opened a substituted log")
	}
	if err := os.Rename(installcounts.LogPath()+".moved", installcounts.LogPath()); err != nil {
		t.Fatal(err)
	}
	w.click(t, "Share install counts")
	if installcounts.Enabled() || a.counts.enabled {
		t.Fatal("opting out left reports on")
	}
	if _, err := os.Stat(installcounts.LogPath()); !os.IsNotExist(err) {
		t.Fatal("opting out left the local log")
	}
}

func TestInstallSharingFitsShortWindows(t *testing.T) {
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	for _, style := range []string{"lithic", "material", "adwaita", "fluent"} {
		t.Run(style, func(t *testing.T) {
			a := settingsFixture(t)
			files := newDesktopFiles(t)
			t.Setenv("LITHIC_DESIGN", style)
			files.wear()
			a.detailList.ScrollTo(4)
			w := newStoreWindow(a, image.Pt(760, 600))
			w.click(t, "Share install counts")
			if _, ok := w.find("View log"); !ok || !installcounts.Enabled() {
				t.Fatal("cannot inspect reports on the smallest window")
			}
			w.click(t, "Share install counts")
			if installcounts.Enabled() {
				t.Fatal("could not opt out")
			}
		})
	}
}

func TestInstallSharingDoesNotClaimConsentOnSaveFailure(t *testing.T) {
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	a := settingsFixture(t)
	if err := os.WriteFile(filepath.Join(os.Getenv("XDG_STATE_HOME"), "ryoku"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	w := newStoreWindow(a, image.Pt(1200, 2400))
	w.click(t, "Share install counts")
	if installcounts.Enabled() || a.counts.enabled || a.settings.sharing.Value {
		t.Fatal("sharing looks enabled even though the preference could not be saved")
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "1")
	w.frames()
	if !strings.Contains(w.labels(), "Sharing is disabled in this preview") {
		t.Fatal("no explanation in preview mode")
	}
}

func TestReportedInstallsFollowWholeOfficialCatalogueItems(t *testing.T) {
	a := treeFixture(t)
	a.counts.enabled = true
	a.counts.totals = map[string]int64{"subshells/iris": 19, "lockscreens/iris": 5, "fastfetch/iris": 4, "rices/iris": 10004}
	e := wholeEntry(t, a, "iris")
	for _, tc := range []struct{ category, part, base, want string }{
		{"subshells", "", "", "15+"},
		{"subshells", "panel", storeorigin.Base, ""},
		{"subshells", "", storeorigin.OldBase, ""},
		{"subshells", "", "https://example.org/mirror", ""},
		{"lockscreen", "", storeorigin.OldBase, "5+"},
		{"fastfetch", "", storeorigin.Base, ""},
		{"rice", "", storeorigin.UnstableBase, "10,000+"},
		{"rice", "", "https://example.org/mirror", ""},
	} {
		item := e
		item.Category, item.Part, item.Release.StoreBase = tc.category, tc.part, tc.base
		if got := a.reportedInstalls(item); got != tc.want {
			t.Errorf("%+v got %q", tc, got)
		}
	}
	a.navigate(viewDiscover)
	a.query.SetText("Shima")
	w := newStoreWindow(a, image.Pt(1260, 3000))
	if !strings.Contains(w.labels(), "15+ reported installs") {
		t.Fatal("missing total on card")
	}
	a.openDesktopEntry(e, time.Now())
	w.frames()
	if !strings.Contains(w.labels(), "Reported installs") || !strings.Contains(w.labels(), "15+") {
		t.Fatal("missing total on item page")
	}
	a.counts.enabled = false
	if a.reportedInstalls(e) != "" {
		t.Error("total shown after disabling")
	}
}

func TestTurningOffInstallSharingCancelsAndDiscardsResults(t *testing.T) {
	a := settingsFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan map[string]int64, 1)
	a.counts = installCountState{enabled: true, totals: map[string]int64{"subshells/iris": 5}, cancel: cancel, pending: done}
	a.counts.stop()
	if ctx.Err() == nil || a.counts.totals != nil {
		t.Fatal("did not cancel outstanding sync")
	}
	done <- map[string]int64{"subshells/iris": 10}
	a.counts.enabled = true
	a.counts.receive()
	if a.counts.pending != nil || a.counts.totals != nil {
		t.Fatal("consumed results from revoked consent")
	}
}
