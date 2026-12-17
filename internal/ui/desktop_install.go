package ui

import (
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// desktopActionState is what an item's page offers to do with it.
type desktopActionState struct {
	action, verb, message     string
	enabled                   bool
	showRemove, removeEnabled bool
}

func (a *App) desktopAction(e desktopcatalog.Entry) desktopActionState {
	free := a.activeJob(e.ID()) == nil && !previewBuild()
	get := free && a.sourceChoices().Customisations && !e.Release.DownloadPaused
	state := desktopActionState{action: "Install", verb: "install", enabled: get, message: "Nothing on your desktop changes until you apply it."}
	if !desktopcatalog.CanApply(e) {
		state.message = "Nothing on your desktop changes until you use it."
	}

	var held *desktopcatalog.Receipt
	for i := range a.desktopReceipts {
		if r := &a.desktopReceipts[i]; r.Holds(e) && (held == nil || r.Source == "" && held.Source != "") {
			held = r
		}
	}
	switch {
	case held == nil:
	case held.Source == "" && !held.HoldsAll(e):
		state.message = "You have only part of " + e.Name + ". Install adds the rest, and Remove takes out the part you have."
	case held.Source == "" && storeorigin.Newer(e.Release.Version, held.Version):
		state.action, state.message = "Update", "Version "+e.Release.Version+" is ready. You have "+held.Version+"."
	case held.Source == "" && storeorigin.Newer(held.Version, e.Release.Version):
		state.action, state.verb, state.enabled, state.message = "Installed", "", false, "Your version is newer than the one in the store."
	case desktopcatalog.CanApply(e):
		state.action, state.verb, state.enabled, state.message = "Apply", "apply", free, "Installed. Apply switches your desktop to it."
		if e.Category == "rice" {
			state.message = "Installed. Ryogami can put your own look back."
		}
	case held.Source != "":
		state.action, state.verb, state.enabled, state.message = "Installed", "", false, "Already installed from "+held.Source+"."
	default:
		state.action, state.message = "Install again", "Installed. Install it again if its files were changed."
	}
	if held != nil {
		state.showRemove = desktopcatalog.CanRemove(e, a.desktopReceipts)
		state.removeEnabled = state.showRemove && free
	}
	if state.verb == "install" && e.Release.Unstable {
		state.message = "This version is still being tested on the unstable track."
	}
	if state.verb == "install" && e.Release.DownloadPaused {
		state.message = e.Release.DownloadPauseReason
	}
	if previewBuild() {
		state.message = "Installing is turned off in this preview."
	}
	return state
}
