package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

type desktopInstallResult struct {
	name    string
	verb    string
	err     error
	updated int
	total   int
	skipped int
}

type desktopActionState struct {
	action         string
	verb           string
	message        string
	enabled        bool
	showRemove     bool
	removeEnabled  bool
	ownedElsewhere bool
}

func (a *App) desktopAction(e desktopcatalog.Entry) desktopActionState {
	state := desktopActionState{
		action:  "Install",
		verb:    "install",
		message: "Install this content from the bundled Ryostore catalogue. Your active desktop will not be changed.",
	}
	if e.Release.StoreBase != "" {
		state.message = "Download and verify this release from Ryostore. Your active desktop will stay the same."
	}
	if e.ProductCategory() == "lockscreens" {
		state.message = "Install this lockscreen locally without changing your active lock screen."
	}
	if e.Category == "fastfetch" {
		state.message = "Install this Fastfetch style locally. Apply it here or in Ryoku Settings."
	}
	if e.Part == "" && e.Release.Metadata.ComponentsOnly {
		state.action = "Install collection"
	}

	var matched *desktopcatalog.Receipt
	for i := range a.desktopReceipts {
		r := &a.desktopReceipts[i]
		if !r.Holds(e) {
			continue
		}
		if matched == nil || r.Source == "" {
			matched = r
			if r.Source == "" {
				break
			}
		}
	}

	if matched == nil {
		state.enabled = a.desktopJob == "" && a.sourceChoices().Customisations && !a.busy
		if e.Release.DownloadPaused {
			state.enabled = false
			state.message = e.Release.DownloadPauseReason
		}
	} else {
		if matched.Source != "" {
			state.ownedElsewhere = true
		}
		state.showRemove = desktopcatalog.CanRemove(e, a.desktopReceipts)
		state.removeEnabled = state.showRemove && a.desktopJob == "" && !a.busy
		if matched.Source == "" && storeorigin.Newer(matched.Version, e.Release.Version) {
			state.action, state.verb = "Installed", ""
			state.message = "Your installed version is newer than this catalogue."
		} else if matched.Source == "" && matched.Version != e.Release.Version {
			state.action, state.verb = "Update", "install"
			state.enabled = !a.busy && a.desktopJob == "" && a.sourceChoices().Customisations && !e.Release.DownloadPaused
			state.message = "A newer version is available. Install it before applying."
		} else if desktopcatalog.CanApply(e) {
			state.action = "Apply"
			state.verb = "apply"
			state.enabled = a.desktopJob == "" && !a.busy
			switch {
			case e.Category == "subshells" && e.Part == "":
				state.message = "Installed. Click Apply to switch your desktop to " + e.Name + "."
			case e.Category == "fastfetch":
				state.message = "Installed. Click Apply to use this Fastfetch style."
			default:
				state.message = "Installed. Click Apply to activate " + e.Name + "."
			}
		} else if state.ownedElsewhere {
			state.action = "Installed"
			state.verb = ""
			state.enabled = false
			state.message = "Already installed from " + matched.Source + "."
		} else {
			if matched.Version == e.Release.Version {
				state.action = "Reinstall"
			} else {
				state.action = "Update"
			}
			if e.Part == "" && matched.Parts != nil && matched.Version == e.Release.Version {
				state.action = "Install remaining components"
			}
			state.enabled = a.desktopJob == "" && a.sourceChoices().Customisations && !a.busy
		}
	}

	if a.desktopJob != "" {
		state.enabled = false
		state.removeEnabled = false
		state.message = a.desktopJobText()
	}
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		state.enabled = false
		state.removeEnabled = false
		state.message = "Installation is disabled in this isolated visual preview."
	}
	return state
}

func (a *App) desktopJobText() string {
	switch a.desktopJobVerb {
	case "apply":
		return "Applying " + a.desktopJob + "…"
	case "remove":
		return "Removing " + a.desktopJob + "…"
	case "update":
		if a.desktopJobDetail != "" {
			return a.desktopJobDetail
		}
		return "Updating " + a.desktopJob + "…"
	default:
		return "Installing " + a.desktopJob + "…"
	}
}

// pendingDesktopUpdates lists every installed collection whose catalogue
// release is newer than its receipt, deduplicated and in the page's A-Z order.
func (a *App) pendingDesktopUpdates() []desktopcatalog.Entry {
	seen := map[string]bool{}
	var entries []desktopcatalog.Entry
	for _, r := range a.desktopReceipts {
		item := a.classifyReceipt(r)
		if !item.hasUpdate {
			continue
		}
		key := item.entry.Release.ID + ":" + item.entry.Category
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, item.entry)
	}
	return entries
}

func (a *App) desktopUpdateCount() int {
	return len(a.pendingDesktopUpdates())
}

// desktopUpdateTargets splits pending updates into the entries that can be
// installed now and the releases whose download is paused.
func (a *App) desktopUpdateTargets() (active, paused []desktopcatalog.Entry) {
	for _, e := range a.pendingDesktopUpdates() {
		if e.Release.DownloadPaused {
			paused = append(paused, e)
			continue
		}
		active = append(active, e)
	}
	return active, paused
}

// updateAllDesktop installs every pending desktop update in one job. Installs
// stay sequential because the content helper writes shared receipt state, and
// nothing is applied, so the active desktop does not change.
func (a *App) desktopUpdateAllControl() (text string, enabled bool) {
	n := a.desktopUpdateCount()
	if n == 0 {
		return "", false
	}
	text = fmt.Sprintf("Update all (%d)", n)
	if a.desktopJob != "" && a.desktopJobVerb == "update" {
		return "Updating…", false
	}
	active, _ := a.desktopUpdateTargets()
	enabled = a.desktopJob == "" && !a.busy && a.sourceChoices().Customisations && len(active) > 0
	return text, enabled
}

func (a *App) updateAllDesktop() {
	if a.desktopJob != "" || a.busy || a.win == nil || !a.sourceChoices().Customisations {
		return
	}
	pending := a.pendingDesktopUpdates()
	entries, pausedEntries := a.desktopUpdateTargets()
	if len(entries) == 0 {
		return
	}
	paused := len(pausedEntries)
	a.desktopJob = fmt.Sprintf("%d components", len(pending))
	a.desktopJobVerb = "update"
	a.desktopJobDetail = ""
	a.desktopMessage = ""
	a.desktopMessageBad = false
	go func() {
		var failures []string
		updated := 0
		for i, e := range entries {
			a.reportDesktopProgress(fmt.Sprintf("Updating %d of %d · %s…", i+1, len(entries), e.Name))
			if a.win != nil {
				a.win.Invalidate()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			err := desktopcatalog.Install(ctx, e)
			cancel()
			if err != nil {
				failures = append(failures, e.Name+": "+err.Error())
				continue
			}
			updated++
		}
		result := desktopInstallResult{
			name:    "components",
			verb:    "update",
			updated: updated,
			total:   len(pending),
			skipped: paused,
		}
		if len(failures) > 0 {
			summary := fmt.Sprintf("%d of %d components updated", updated, len(pending))
			if paused > 0 {
				summary += fmt.Sprintf(", %d paused skipped", paused)
			}
			result.err = fmt.Errorf("%s. %s", summary, strings.Join(failures, "; "))
		}
		a.desktopResult <- result
		if a.win != nil {
			a.win.Invalidate()
		}
	}()
}

func (a *App) reportDesktopProgress(text string) {
	select {
	case a.desktopProgress <- text:
	default:
	}
}

func (a *App) desktopInstallInfo(e desktopcatalog.Entry) (action, message string, enabled, ownedElsewhere bool) {
	state := a.desktopAction(e)
	return state.action, state.message, state.enabled, state.ownedElsewhere
}

func (a *App) desktopActionButtons(gtx layout.Context, e desktopcatalog.Entry, state desktopActionState) layout.Dimensions {
	primary := func(gtx layout.Context) layout.Dimensions {
		if state.enabled && a.desktopInstallButton.Clicked(gtx) {
			switch state.verb {
			case "apply":
				a.applyDesktop(e)
			case "install":
				a.installDesktop(e)
			}
		}
		if !state.enabled {
			gtx = gtx.Disabled()
		}
		return button(a.theme, &a.desktopInstallButton, state.action, true).Layout(gtx)
	}
	if !state.showRemove {
		return primary(gtx)
	}
	remove := func(gtx layout.Context) layout.Dimensions {
		if state.removeEnabled && a.desktopRemoveButton.Clicked(gtx) {
			a.removeDesktop(e)
		}
		if !state.removeEnabled {
			gtx = gtx.Disabled()
		}
		return button(a.theme, &a.desktopRemoveButton, "Remove", false).Layout(gtx)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(primary),
		layout.Rigid(layout.Spacer{Width: 8}.Layout),
		layout.Rigid(remove),
	)
}

func (a *App) desktopInstallPanel(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	state := a.desktopAction(e)
	return boxed(gtx, colors.surface2, mediaBorder(), 16, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label(a.theme, 13, state.message, colors.subtle).Layout),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.desktopActionButtons(gtx, e, state)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.desktopMessage == "" {
					return layout.Dimensions{}
				}
				ink := colors.ok
				if a.desktopMessageBad {
					ink = colors.bad
				}
				return layout.Inset{Top: 12}.Layout(gtx, label(a.theme, 13, a.desktopMessage, ink).Layout)
			}),
		)
	})
}

func (a *App) runDesktopJob(name, verb string, fn func(context.Context) error) {
	if a.desktopJob != "" || a.busy || a.win == nil {
		return
	}
	a.desktopJob = name
	a.desktopJobVerb = verb
	a.desktopMessage = ""
	a.desktopMessageBad = false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := fn(ctx)
		a.desktopResult <- desktopInstallResult{name: name, verb: verb, err: err}
		a.win.Invalidate()
	}()
}

func (a *App) installDesktop(e desktopcatalog.Entry) {
	a.runDesktopJob(e.Name, "install", func(ctx context.Context) error {
		return desktopcatalog.Install(ctx, e)
	})
}

func (a *App) applyDesktop(e desktopcatalog.Entry) {
	receipts := append([]desktopcatalog.Receipt(nil), a.desktopReceipts...)
	a.runDesktopJob(e.Name, "apply", func(ctx context.Context) error {
		return desktopcatalog.Apply(ctx, e, receipts)
	})
}

func (a *App) removeDesktop(e desktopcatalog.Entry) {
	receipts := append([]desktopcatalog.Receipt(nil), a.desktopReceipts...)
	a.runDesktopJob(e.Name, "remove", func(ctx context.Context) error {
		return desktopcatalog.Remove(ctx, e, receipts)
	})
}
