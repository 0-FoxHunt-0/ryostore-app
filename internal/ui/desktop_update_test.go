package ui

import (
	"image"
	"testing"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func updateTestApp() *App {
	entries := []desktopcatalog.Entry{
		{Release: desktopcatalog.Release{ID: "fresh", Name: "Fresh", Version: "2.0.0"}, Category: "subshells", Name: "Fresh"},
		{Release: desktopcatalog.Release{ID: "current", Name: "Current", Version: "1.0.0"}, Category: "subshells", Name: "Current"},
		{Release: desktopcatalog.Release{ID: "paused", Name: "Paused", Version: "3.0.0", DownloadPaused: true}, Category: "subshells", Name: "Paused"},
		{Release: desktopcatalog.Release{ID: "outside", Name: "Outside", Version: "9.0.0"}, Category: "subshells", Name: "Outside"},
	}
	receipts := []desktopcatalog.Receipt{
		{Category: "subshells", ID: "fresh", Name: "Fresh", Version: "1.0.0"},
		{Category: "subshells", ID: "current", Name: "Current", Version: "1.0.0"},
		{Category: "subshells", ID: "paused", Name: "Paused", Version: "1.0.0"},
		{Category: "subshells", ID: "outside", Name: "Outside", Version: "1.0.0", Source: "flatpak"},
	}
	return &App{desktopEntries: entries, desktopReceipts: receipts}
}

func TestPendingDesktopUpdates(t *testing.T) {
	a := updateTestApp()

	pending := a.pendingDesktopUpdates()
	if len(pending) != 2 || pending[0].Release.ID != "fresh" || pending[1].Release.ID != "paused" {
		t.Fatalf("unexpected pending updates: %+v", pending)
	}
	if got := a.desktopUpdateCount(); got != 2 {
		t.Fatalf("update count = %d, want 2", got)
	}

	active, paused := a.desktopUpdateTargets()
	if len(active) != 1 || active[0].Release.ID != "fresh" {
		t.Fatalf("unexpected active updates: %+v", active)
	}
	if len(paused) != 1 || paused[0].Release.ID != "paused" {
		t.Fatalf("unexpected paused updates: %+v", paused)
	}
}

func TestPendingDesktopUpdatesNoneWhenCurrent(t *testing.T) {
	a := updateTestApp()
	a.desktopReceipts = a.desktopReceipts[:1]
	a.desktopReceipts[0].Version = "2.0.0"

	if pending := a.pendingDesktopUpdates(); len(pending) != 0 {
		t.Fatalf("expected no updates, got %+v", pending)
	}
}

func TestDesktopJobTextUpdate(t *testing.T) {
	a := &App{desktopJob: "3 components", desktopJobVerb: "update"}
	if got := a.desktopJobText(); got != "Updating 3 components…" {
		t.Fatalf("job text = %q", got)
	}
	a.desktopJobDetail = "Updating 2 of 3 · Fresh…"
	if got := a.desktopJobText(); got != a.desktopJobDetail {
		t.Fatalf("job text = %q, want detail", got)
	}
}

func TestDesktopUpdateAllControl(t *testing.T) {
	a := updateTestApp()
	text, enabled := a.desktopUpdateAllControl()
	if text != "Update all (2)" || !enabled {
		t.Fatalf("control = %q enabled=%v, want Update all (2) enabled", text, enabled)
	}

	a.desktopJob, a.desktopJobVerb, a.desktopJobID = "Fresh", "install", "fresh:"
	text, enabled = a.desktopUpdateAllControl()
	if text != "Updating…" || enabled {
		t.Fatalf("busy control = %q enabled=%v", text, enabled)
	}

	a.desktopJobID = "other:"
	text, enabled = a.desktopUpdateAllControl()
	if text != "Queue all (1)" || !enabled {
		t.Fatalf("queue-all control = %q enabled=%v", text, enabled)
	}

	a.desktopJob, a.desktopJobVerb = "", ""
	a.state = &state.Store{Data: state.Data{Sources: &state.SourceChoices{}}}
	text, enabled = a.desktopUpdateAllControl()
	if text != "Update all (2)" || enabled {
		t.Fatalf("customisations-off control = %q enabled=%v", text, enabled)
	}

	a.state = nil
	a.desktopReceipts = a.desktopReceipts[2:3]
	text, enabled = a.desktopUpdateAllControl()
	if text != "Update all (1)" || enabled {
		t.Fatalf("paused-only control = %q enabled=%v", text, enabled)
	}

	a.desktopReceipts = nil
	text, enabled = a.desktopUpdateAllControl()
	if text != "" || enabled {
		t.Fatalf("empty control = %q enabled=%v", text, enabled)
	}
}

func TestUpdateAllDesktopGates(t *testing.T) {
	a := updateTestApp()
	a.win = new(app.Window)
	a.state = &state.Store{Data: state.Data{Sources: &state.SourceChoices{}}}
	a.updateAllDesktop()
	if a.desktopJob != "" {
		t.Fatalf("started a job with customisations off: %q", a.desktopJob)
	}

	a.state = nil
	a.desktopReceipts = a.desktopReceipts[2:3]
	a.updateAllDesktop()
	if a.desktopJob != "" {
		t.Fatalf("started a job with only paused updates: %q", a.desktopJob)
	}
}

func TestDesktopInstalledRendersUpdateAll(t *testing.T) {
	a := updateTestApp()
	a.theme = newTheme()
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Min: image.Pt(960, 700), Max: image.Pt(960, 700)},
	}
	d := a.desktopInstalled(gtx)
	if d.Size.X != 960 || d.Size.Y <= 0 {
		t.Fatalf("unexpected dims %v", d.Size)
	}

	a.desktopMessage = "2 components updated."
	a.desktopMessageBad = false
	ops.Reset()
	d = a.desktopInstalled(gtx)
	if d.Size.Y <= 0 {
		t.Fatalf("message layout collapsed: %v", d.Size)
	}
}

func TestDesktopMeterFraction(t *testing.T) {
	a := &App{}
	if got := a.desktopMeterFraction(); got != -1 {
		t.Fatalf("idle fraction = %v", got)
	}
	a.desktopMeterOn = true
	a.desktopMeterDone, a.desktopMeterTotal = 25, 100
	if got := a.desktopMeterFraction(); got != 0.25 {
		t.Fatalf("fraction = %v", got)
	}
	a.desktopMeterTotal = 0
	if got := a.desktopMeterFraction(); got != -1 {
		t.Fatalf("indeterminate = %v", got)
	}
}

func TestDesktopJobProgressStrip(t *testing.T) {
	a := updateTestApp()
	a.theme = newTheme()
	a.desktopJob = "Fresh"
	a.desktopJobVerb = "install"
	a.desktopMeterOn = true
	a.desktopMeterStage = "download"
	a.desktopMeterDone, a.desktopMeterTotal = 3, 10
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Min: image.Pt(400, 40), Max: image.Pt(400, 200)},
	}
	d := a.desktopJobProgressStrip(gtx, 16)
	if d.Size.Y <= 0 {
		t.Fatalf("strip collapsed: %v", d.Size)
	}
	a.desktopJobVerb = "apply"
	ops.Reset()
	if d := a.desktopJobProgressStrip(gtx, 16); d.Size.Y != 0 {
		t.Fatalf("apply should hide strip: %v", d.Size)
	}
}

func TestDesktopInstallStageLabel(t *testing.T) {
	if got := desktopInstallStageLabel("download"); got != "Downloading" {
		t.Fatalf("got %q", got)
	}
	if got := desktopInstallStageLabel(""); got != "Working" {
		t.Fatalf("got %q", got)
	}
}
