package ui

import (
	"context"
	"fmt"
	"os"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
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

	canCustomise := a.sourceChoices().Customisations && !a.busy
	if matched == nil {
		state.enabled = a.desktopJob == "" && canCustomise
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
			state.enabled = a.desktopJob == "" && canCustomise && !e.Release.DownloadPaused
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
			state.verb = "install"
			state.enabled = a.desktopJob == "" && canCustomise
		}
	}

	a.applyDesktopQueueAction(&state, e, canCustomise && !e.Release.DownloadPaused)

	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		state.enabled = false
		state.removeEnabled = false
		state.message = "Installation is disabled in this isolated visual preview."
	}
	return state
}

// applyDesktopQueueAction overlays Queue / Stop / busy states when a download
// is already running or this entry is waiting in the install queue.
func (a *App) applyDesktopQueueAction(state *desktopActionState, e desktopcatalog.Entry, canQueue bool) {
	if a.desktopJobID == e.ID() && a.desktopDownloadBusy() {
		state.enabled = false
		state.removeEnabled = false
		state.message = a.desktopJobText()
		return
	}
	if a.desktopQueued(e) {
		state.action = "Stop"
		state.verb = "dequeue"
		state.enabled = true
		state.removeEnabled = false
		state.message = "Queued. Stop removes it from the install queue."
		return
	}
	if a.desktopDownloadBusy() && state.verb == "install" && canQueue {
		state.action = "Queue"
		state.verb = "enqueue"
		state.enabled = true
		state.removeEnabled = false
		state.message = "A download is in progress. Queue this to run next."
		return
	}
	if a.desktopJob != "" {
		state.enabled = false
		state.removeEnabled = false
		state.message = a.desktopJobText()
	}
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

// desktopUpdateAllControl labels the Installed header action. While a download
// is already running it becomes Queue all so pending updates join the queue.
func (a *App) desktopUpdateAllControl() (text string, enabled bool) {
	n := a.desktopUpdateCount()
	if n == 0 {
		return "", false
	}
	active, _ := a.desktopUpdateTargets()
	pendingQueue := a.desktopQueueableUpdateCount(active)
	if a.desktopQueueBatch && (a.desktopDownloadBusy() || len(a.desktopQueue) > 0) {
		return "Updating…", false
	}
	if a.desktopDownloadBusy() {
		if pendingQueue == 0 {
			return "Updating…", false
		}
		return fmt.Sprintf("Queue all (%d)", pendingQueue), !a.busy && a.sourceChoices().Customisations
	}
	if a.desktopJob != "" {
		return fmt.Sprintf("Update all (%d)", n), false
	}
	text = fmt.Sprintf("Update all (%d)", n)
	enabled = !a.busy && a.sourceChoices().Customisations && len(active) > 0
	return text, enabled
}

func (a *App) desktopQueueableUpdateCount(active []desktopcatalog.Entry) int {
	n := 0
	for _, e := range active {
		if a.desktopJobID == e.ID() || a.desktopQueued(e) {
			continue
		}
		n++
	}
	return n
}

// updateAllDesktop enqueues every pending desktop update. Installs stay
// sequential through the shared queue because the content helper writes shared
// receipt state, and nothing is applied, so the active desktop does not change.
func (a *App) updateAllDesktop() {
	if a.busy || a.win == nil || !a.sourceChoices().Customisations {
		return
	}
	if a.desktopJob != "" && !a.desktopDownloadBusy() {
		return
	}
	entries, pausedEntries := a.desktopUpdateTargets()
	if len(entries) == 0 {
		return
	}
	a.desktopQueueBatch = true
	a.desktopQueueBatchDone = 0
	a.desktopQueueBatchTotal = len(entries)
	a.desktopQueueBatchSkipped = len(pausedEntries)
	a.desktopMessage = ""
	a.desktopMessageBad = false
	for _, e := range entries {
		a.enqueueDesktopInstall(e)
	}
}

func (a *App) reportDesktopProgress(text string) {
	select {
	case a.desktopProgress <- text:
	default:
	}
}

func (a *App) clearDesktopMeter() {
	a.desktopMeterOn = false
	a.desktopMeterStage = ""
	a.desktopMeterDone = 0
	a.desktopMeterTotal = 0
}

func (a *App) clearDesktopQueueBatch() {
	a.desktopQueueBatch = false
	a.desktopQueueBatchDone = 0
	a.desktopQueueBatchTotal = 0
	a.desktopQueueBatchSkipped = 0
}

func (a *App) desktopDownloadBusy() bool {
	return a.desktopJob != "" && (a.desktopJobVerb == "install" || a.desktopJobVerb == "update")
}

func (a *App) desktopQueued(e desktopcatalog.Entry) bool {
	id := e.ID()
	for _, queued := range a.desktopQueue {
		if queued.ID() == id {
			return true
		}
	}
	return false
}

func (a *App) enqueueDesktopInstall(e desktopcatalog.Entry) {
	if a.desktopJobID == e.ID() || a.desktopQueued(e) {
		return
	}
	if a.desktopJob == "" && !a.busy {
		a.startDesktopInstall(e)
		return
	}
	if !a.desktopDownloadBusy() {
		return
	}
	a.desktopQueue = append(a.desktopQueue, e)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) dequeueDesktopInstall(e desktopcatalog.Entry) {
	id := e.ID()
	kept := a.desktopQueue[:0]
	for _, queued := range a.desktopQueue {
		if queued.ID() == id {
			continue
		}
		kept = append(kept, queued)
	}
	a.desktopQueue = kept
	if a.win != nil {
		a.win.Invalidate()
	}
}

// drainDesktopQueue starts the next queued install. Returns true when a job began.
func (a *App) drainDesktopQueue() bool {
	if a.desktopJob != "" || a.busy || len(a.desktopQueue) == 0 {
		return false
	}
	next := a.desktopQueue[0]
	a.desktopQueue = a.desktopQueue[1:]
	a.startDesktopInstall(next)
	return true
}

func (a *App) reportDesktopMeter(prog desktopcatalog.InstallProgress) {
	if a.desktopMeter == nil {
		return
	}
	select {
	case a.desktopMeter <- prog:
	default:
		select {
		case <-a.desktopMeter:
		default:
		}
		select {
		case a.desktopMeter <- prog:
		default:
		}
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

// withInstallTracking adds stall cancel and progress reporting around an install.
func (a *App) withInstallTracking(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel, bump := desktopcatalog.WithInstallStallCancel(parent)
	bump()
	ctx = desktopcatalog.WithInstallProgress(ctx, func(prog desktopcatalog.InstallProgress) {
		bump()
		a.reportDesktopMeter(prog)
	})
	return ctx, cancel
}

func desktopInstallStageLabel(stage string) string {
	switch stage {
	case "download":
		return "Downloading"
	case "extract":
		return "Extracting"
	case "verify":
		return "Verifying"
	case "apply":
		return "Applying"
	default:
		return "Working"
	}
}

func (a *App) desktopMeterFraction() float64 {
	if !a.desktopMeterOn {
		return -1
	}
	if a.desktopMeterTotal > 0 {
		return float64(a.desktopMeterDone) / float64(a.desktopMeterTotal)
	}
	return -1
}

func (a *App) desktopJobProgressStrip(gtx layout.Context, inset unit.Dp) layout.Dimensions {
	if a.desktopJob == "" || (a.desktopJobVerb != "install" && a.desktopJobVerb != "update") {
		return layout.Dimensions{}
	}
	labelText := a.desktopJobText()
	if a.desktopMeterOn && a.desktopMeterStage != "" {
		stage := desktopInstallStageLabel(a.desktopMeterStage)
		if a.desktopMeterTotal > 0 {
			labelText = fmt.Sprintf("%s · %s (%d/%d)", a.desktopJobText(), stage, a.desktopMeterDone, a.desktopMeterTotal)
		} else {
			labelText = fmt.Sprintf("%s · %s…", a.desktopJobText(), stage)
		}
	}
	fraction := a.desktopMeterFraction()
	return layout.Inset{Left: inset, Right: inset, Bottom: 10, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label(a.theme, 12, labelText, colors.accent).Layout),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.BladeProgress{
					Fraction: fraction,
					Active:   true,
				}.Layout(gtx, sharedTheme)
			}),
		)
	})
}

func (a *App) desktopInstallInfo(e desktopcatalog.Entry) (action, message string, enabled, ownedElsewhere bool) {
	state := a.desktopAction(e)
	return state.action, state.message, state.enabled, state.ownedElsewhere
}

func (a *App) desktopActionButtons(gtx layout.Context, e desktopcatalog.Entry, state desktopActionState) layout.Dimensions {
	primaryClick := a.desktopClickable("action:" + e.ID())
	primary := func(gtx layout.Context) layout.Dimensions {
		if state.enabled && primaryClick.Clicked(gtx) {
			switch state.verb {
			case "apply":
				a.applyDesktop(e)
			case "install":
				a.installDesktop(e)
			case "enqueue":
				a.enqueueDesktopInstall(e)
			case "dequeue":
				a.dequeueDesktopInstall(e)
			}
		}
		btnGTX := gtx
		if !state.enabled {
			btnGTX = gtx.Disabled()
		}
		return button(a.theme, primaryClick, state.action, true).Layout(btnGTX)
	}
	if !state.showRemove {
		return primary(gtx)
	}
	removeClick := a.desktopClickable("remove:" + e.ID())
	remove := func(gtx layout.Context) layout.Dimensions {
		if state.removeEnabled && removeClick.Clicked(gtx) {
			a.removeDesktop(e)
		}
		btnGTX := gtx
		if !state.removeEnabled {
			btnGTX = gtx.Disabled()
		}
		return button(a.theme, removeClick, "Remove", false).Layout(btnGTX)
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
				if a.desktopJob == "" || (a.desktopJobVerb != "install" && a.desktopJobVerb != "update") {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.BladeProgress{
						Fraction: a.desktopMeterFraction(),
						Active:   true,
					}.Layout(gtx, sharedTheme)
				})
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

func (a *App) runDesktopJob(name, id, verb string, fn func(context.Context) error) {
	if a.desktopJob != "" || a.busy || a.win == nil {
		return
	}
	a.desktopJob = name
	a.desktopJobID = id
	a.desktopJobVerb = verb
	a.desktopJobDetail = ""
	a.clearDesktopMeter()
	a.desktopMessage = ""
	a.desktopMessageBad = false
	go func() {
		parent, parentCancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer parentCancel()
		ctx := parent
		cancel := func() {}
		if verb == "install" {
			ctx, cancel = a.withInstallTracking(parent)
		}
		defer cancel()
		err := fn(ctx)
		a.desktopResult <- desktopInstallResult{name: name, verb: verb, err: err}
		a.win.Invalidate()
	}()
}

func (a *App) startDesktopInstall(e desktopcatalog.Entry) {
	a.runDesktopJob(e.Name, e.ID(), "install", func(ctx context.Context) error {
		return desktopcatalog.Install(ctx, e)
	})
}

func (a *App) installDesktop(e desktopcatalog.Entry) {
	a.enqueueDesktopInstall(e)
}

func (a *App) applyDesktop(e desktopcatalog.Entry) {
	receipts := append([]desktopcatalog.Receipt(nil), a.desktopReceipts...)
	a.runDesktopJob(e.Name, e.ID(), "apply", func(ctx context.Context) error {
		return desktopcatalog.Apply(ctx, e, receipts)
	})
}

func (a *App) removeDesktop(e desktopcatalog.Entry) {
	receipts := append([]desktopcatalog.Receipt(nil), a.desktopReceipts...)
	a.runDesktopJob(e.Name, e.ID(), "remove", func(ctx context.Context) error {
		return desktopcatalog.Remove(ctx, e, receipts)
	})
}
