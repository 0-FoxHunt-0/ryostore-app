package ui

import (
	"testing"

	"gioui.org/app"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func TestDesktopActionQueueAndStop(t *testing.T) {
	a := updateTestApp()
	fresh := a.desktopEntries[0]
	paused := a.desktopEntries[2]

	state := a.desktopAction(fresh)
	if state.action != "Update" || state.verb != "install" || !state.enabled {
		t.Fatalf("idle update = %+v", state)
	}

	a.desktopJob = "Other"
	a.desktopJobID = "other:"
	a.desktopJobVerb = "install"
	state = a.desktopAction(fresh)
	if state.action != "Queue" || state.verb != "enqueue" || !state.enabled {
		t.Fatalf("queue action = %+v", state)
	}

	a.desktopQueue = []desktopcatalog.Entry{fresh}
	state = a.desktopAction(fresh)
	if state.action != "Stop" || state.verb != "dequeue" || !state.enabled {
		t.Fatalf("stop action = %+v", state)
	}
	if got := state.message; got != "Queued. Stop removes it from the install queue." {
		t.Fatalf("queue message = %q", got)
	}

	a.desktopJobID = fresh.ID()
	a.desktopQueue = nil
	state = a.desktopAction(fresh)
	if state.enabled || state.message == "" {
		t.Fatalf("active job should disable: %+v", state)
	}

	a.desktopJobID = "other:"
	state = a.desktopAction(paused)
	if state.action == "Queue" && state.enabled {
		t.Fatalf("paused release should not queue: %+v", state)
	}
}

func TestEnqueueDequeueAndDrain(t *testing.T) {
	a := updateTestApp()
	a.win = new(app.Window)
	fresh := a.desktopEntries[0]
	current := a.desktopEntries[1]
	// Make current look updatable so we can queue a second entry.
	a.desktopReceipts[1].Version = "0.9.0"

	a.desktopJob = "Fresh"
	a.desktopJobID = fresh.ID()
	a.desktopJobVerb = "install"
	a.enqueueDesktopInstall(current)
	if len(a.desktopQueue) != 1 || a.desktopQueue[0].ID() != current.ID() {
		t.Fatalf("queue = %+v", a.desktopQueue)
	}
	a.enqueueDesktopInstall(current)
	if len(a.desktopQueue) != 1 {
		t.Fatalf("duplicate enqueue grew queue: %+v", a.desktopQueue)
	}

	a.dequeueDesktopInstall(current)
	if len(a.desktopQueue) != 0 {
		t.Fatalf("dequeue left %d", len(a.desktopQueue))
	}

	a.enqueueDesktopInstall(current)
	a.desktopJob, a.desktopJobID, a.desktopJobVerb = "", "", ""
	if !a.drainDesktopQueue() {
		t.Fatal("drain did not start next job")
	}
	if a.desktopJob != current.Name || a.desktopJobID != current.ID() || a.desktopJobVerb != "install" {
		t.Fatalf("started job = %q id=%q verb=%q", a.desktopJob, a.desktopJobID, a.desktopJobVerb)
	}
	if len(a.desktopQueue) != 0 {
		t.Fatalf("queue not emptied: %+v", a.desktopQueue)
	}
}

func TestUpdateAllEnqueuesThroughSharedQueue(t *testing.T) {
	a := updateTestApp()
	a.win = new(app.Window)
	// Two active updates.
	a.desktopEntries = append(a.desktopEntries, desktopcatalog.Entry{
		Release: desktopcatalog.Release{ID: "second", Name: "Second", Version: "2.0.0"}, Category: "subshells", Name: "Second",
	})
	a.desktopReceipts = append(a.desktopReceipts, desktopcatalog.Receipt{
		Category: "subshells", ID: "second", Name: "Second", Version: "1.0.0",
	})

	a.updateAllDesktop()
	if !a.desktopQueueBatch {
		t.Fatal("expected batch flag")
	}
	if a.desktopJob == "" {
		t.Fatal("expected first install to start")
	}
	if len(a.desktopQueue) != 1 {
		t.Fatalf("expected one queued after first start, got %d", len(a.desktopQueue))
	}

	// Manual Queue all while another download is already active.
	b := updateTestApp()
	b.win = new(app.Window)
	b.desktopJob = "Other"
	b.desktopJobID = "other:"
	b.desktopJobVerb = "install"
	b.updateAllDesktop()
	if !b.desktopQueueBatch {
		t.Fatal("expected batch when queueing onto a running download")
	}
	if len(b.desktopQueue) != 1 || b.desktopQueue[0].Release.ID != "fresh" {
		t.Fatalf("queue = %+v", b.desktopQueue)
	}
}

func TestEnqueueIgnoredWhenApplyBusy(t *testing.T) {
	a := updateTestApp()
	a.win = new(app.Window)
	a.desktopJob = "Fresh"
	a.desktopJobID = "fresh:"
	a.desktopJobVerb = "apply"
	a.enqueueDesktopInstall(a.desktopEntries[0])
	if len(a.desktopQueue) != 0 {
		t.Fatalf("queued during apply: %+v", a.desktopQueue)
	}
}

func TestDesktopActionCustomisationsGateQueue(t *testing.T) {
	a := updateTestApp()
	a.desktopJob = "Other"
	a.desktopJobID = "other:"
	a.desktopJobVerb = "install"
	a.state = &state.Store{Data: state.Data{Sources: &state.SourceChoices{}}}
	state := a.desktopAction(a.desktopEntries[0])
	if state.action == "Queue" && state.enabled {
		t.Fatalf("customisations off should not enable queue: %+v", state)
	}
}
