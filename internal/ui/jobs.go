package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

const viewDownloads = "downloads"

type jobState int

const (
	jobWaiting jobState = iota
	jobRunning
	jobDone
	jobFailed
)

// job is one change to this computer. Those of one lane wait for each other,
// because two of them would meet in the same package manager or the same
// receipts; different lanes run side by side.
type job struct {
	key, name, verb string
	lane            string
	entry           *desktopcatalog.Entry
	app             *model.Application
	plan            *provider.Plan
	run             func(context.Context) (string, error)

	state    jobState
	progress desktopcatalog.Progress // under App.mu while it runs
	err      error
	output   string
	motion   kit.BladeMotion
}

type jobResult struct {
	job    *job
	output string
	err    error
}

func (j *job) active() bool { return j.state == jobWaiting || j.state == jobRunning }

const (
	laneDesktop = "desktop"
	// laneSystem is for what runs as administrator
	laneSystem = "system"
)

// laneOf is the lane of an app's change, and laneWidth how many changes a lane
// takes at once: only Flatpak locks its store by itself.
func laneOf(plan provider.Plan) string {
	if slices.ContainsFunc(plan.Steps, func(s provider.Step) bool { return s.Elevated }) {
		return laneSystem
	}
	switch plan.Variant.Kind {
	case model.ProviderNixProfile, model.ProviderNixFlake:
		return "nix"
	}
	return string(plan.Variant.Kind)
}

// finishChanges sees the changes through that were asked for before the window
// was closed.
func (a *App) finishChanges() {
	for a.activeJobs() > 0 {
		a.finishJob(<-a.jobCh, time.Now())
	}
}

func laneWidth(lane string) int { return choose(lane == string(model.ProviderFlatpak), 3, 1) }

func (a *App) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

// jobFor is the last change asked for on an item or an app.
func (a *App) jobFor(key string) *job {
	for i := len(a.jobs) - 1; i >= 0; i-- {
		if a.jobs[i].key == key {
			return a.jobs[i]
		}
	}
	return nil
}

func (a *App) activeJob(key string) *job {
	if j := a.jobFor(key); j != nil && j.active() {
		return j
	}
	return nil
}

func (a *App) activeJobs() int {
	n := 0
	for _, j := range a.jobs {
		if j.active() {
			n++
		}
	}
	return n
}

// addJob lines a change up, unless that item has one already.
func (a *App) addJob(j *job) {
	if a.activeJob(j.key) != nil {
		return
	}
	a.jobs = slices.DeleteFunc(a.jobs, func(old *job) bool { return old.key == j.key })
	a.jobs = append(a.jobs, j)
	a.startJobs()
	a.redraw()
}

// dropJob takes a waiting change out of the queue.
func (a *App) dropJob(j *job) {
	a.jobs = slices.DeleteFunc(a.jobs, func(other *job) bool { return other == j })
}

func (a *App) startJobs() {
	if a.jobCh == nil {
		a.jobCh = make(chan jobResult, 16)
	}
	running := map[string]int{}
	for _, j := range a.jobs {
		if j.state == jobRunning {
			running[j.lane]++
		}
	}
	for _, j := range a.jobs {
		if j.state != jobWaiting || running[j.lane] >= laneWidth(j.lane) {
			continue
		}
		running[j.lane]++
		j.state = jobRunning
		results := a.jobCh
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			output, err := j.run(desktopcatalog.WithProgress(ctx, func(p desktopcatalog.Progress) {
				a.mu.Lock()
				j.progress = p
				a.mu.Unlock()
				a.redraw()
			}))
			results <- jobResult{j, output, err}
			a.redraw()
		}()
	}
}

func (a *App) consumeJobs() {
	for {
		select {
		case r := <-a.jobCh:
			a.finishJob(r, time.Now())
		default:
			return
		}
	}
}

func (a *App) finishJob(r jobResult, now time.Time) {
	j := r.job
	j.state, j.err, j.output = choose(r.err == nil, jobDone, jobFailed), r.err, r.output
	if j.entry != nil {
		a.desktopReceipts, a.receiptProblems = desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	}
	if j.plan != nil {
		_ = a.state.Record(state.Transaction{
			AppID: j.plan.AppID, AppName: j.plan.AppName, Provider: j.plan.Variant.Kind,
			Package: j.plan.Variant.Package, Operation: j.plan.Operation, Distro: j.plan.Distro,
			At: now, Success: r.err == nil, Error: errorText(r.err),
		})
		if r.err == nil {
			a.updates = slices.DeleteFunc(a.updates, func(u service.Update) bool { return u.App.ID == j.app.ID })
			a.updateApps = uniqueApplicationsFromUpdates(a.updates)
		}
		a.inspect(*j.app)
		a.startScan(a.view == viewUpdates)
	}
	a.startJobs()
	if r.err != nil {
		a.notice(now, j.name+" "+jobFailure[j.verb]+".", "See why", func() { a.navigate(viewDownloads) })
		return
	}
	if e := j.entry; e != nil && j.verb == "install" && desktopcatalog.CanApply(*e) {
		a.notice(now, j.name+" is installed.", "Apply", func() { a.applyDesktop(*e) })
		return
	}
	a.notice(now, j.name+" "+jobSuccess[j.verb]+".", "", nil)
}

var (
	jobWords   = map[string]string{"install": "Installing", "update": "Updating", "remove": "Removing", "apply": "Applying"}
	jobSuccess = map[string]string{"install": "is installed", "update": "is up to date", "remove": "is removed", "apply": "is applied"}
	jobFailure = map[string]string{"install": "could not be installed", "update": "could not be updated", "remove": "could not be removed", "apply": "could not be applied"}
)

// jobFraction is how far a running job is, or -1 while nobody can tell.
func (a *App) jobFraction(j *job) float64 {
	if j.entry == nil || j.verb == "apply" || j.verb == "remove" {
		return -1
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return j.progress.Fraction()
}

// jobText says in words what is happening to an item.
func (a *App) jobText(j *job) string {
	switch j.state {
	case jobWaiting:
		return "Waiting for its turn"
	case jobDone:
		text := strings.TrimPrefix(jobSuccess[j.verb], "is ")
		return strings.ToUpper(text[:1]) + text[1:]
	case jobFailed:
		text := jobFailure[j.verb]
		return strings.ToUpper(text[:1]) + text[1:]
	}
	a.mu.RLock()
	p := j.progress
	a.mu.RUnlock()
	switch {
	case p.Stage == "download" && p.Total > 0:
		return fmt.Sprintf("Downloading, %s of %s", megabytes(p.Done), megabytes(p.Total))
	case p.Stage == "extract":
		return "Unpacking"
	case p.Stage == "verify":
		return "Checking the files"
	}
	return jobWords[j.verb]
}

func megabytes(n int64) string {
	mb := float64(n) / 1e6
	if mb < 10 {
		return fmt.Sprintf("%.1f MB", mb)
	}
	return fmt.Sprintf("%.0f MB", mb)
}

// jobShort is jobText for a place as small as a button.
func (a *App) jobShort(j *job) string {
	if j.state == jobWaiting {
		return "Waiting"
	}
	if f := a.jobFraction(j); f >= 0 {
		return fmt.Sprintf("%d%%", int(f*100))
	}
	return jobWords[j.verb]
}

func (a *App) jobBar(gtx layout.Context, j *job) layout.Dimensions {
	if j.state == jobWaiting {
		return kit.BladeProgress{}.Layout(gtx, sharedTheme)
	}
	return kit.BladeProgress{Fraction: a.jobFraction(j), Active: true, Motion: &j.motion}.Layout(gtx, sharedTheme)
}

// jobMark stands in a button's place while its item is being changed.
func (a *App) jobMark(gtx layout.Context, j *job, width unit.Dp) layout.Dimensions {
	gtx.Constraints.Min = image.Pt(gtx.Dp(width), 0)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := label(a.theme, 12, a.jobShort(j), colors.bright)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.jobBar(gtx, j) }),
	)
}

// jobStrip runs along the foot of every page while something is changing.
func (a *App) jobStrip(gtx layout.Context) layout.Dimensions {
	var now *job
	running, waiting := 0, 0
	for _, j := range a.jobs {
		switch j.state {
		case jobRunning:
			running++
			if now == nil {
				now = j
			}
		case jobWaiting:
			waiting++
		}
	}
	if now == nil || a.view == viewDownloads && a.desktopSelected == "" && a.selectedID == "" && !a.searching() {
		return layout.Dimensions{}
	}
	show := a.desktopPlaque("downloads:show")
	if show.Clicked(gtx) {
		a.navigate(viewDownloads)
		gtx.Execute(op.InvalidateCmd{})
	}
	var others []string
	if running > 1 {
		others = append(others, fmt.Sprintf("%d more running", running-1))
	}
	if waiting > 0 {
		others = append(others, fmt.Sprintf("%d waiting", waiting))
	}
	return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return panel(gtx, func(gtx layout.Context) layout.Dimensions {
			name, text, more := mediumLabel(a.theme, 13, jobWords[now.verb]+" "+now.name, colors.bright), label(a.theme, 12, a.jobText(now), colors.subtle), label(a.theme, 12, strings.Join(others, ", "), colors.subtle)
			name.MaxLines, text.MaxLines, more.MaxLines = 1, 1, 1
			if a.jobText(now) == jobWords[now.verb] {
				text.Text = ""
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(name.Layout), layout.Rigid(layout.Spacer{Width: 12}.Layout),
								layout.Flexed(1, text.Layout), layout.Rigid(more.Layout))
						}),
						layout.Rigid(layout.Spacer{Height: 8}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.jobBar(gtx, now) }),
					)
				}),
				layout.Rigid(layout.Spacer{Width: 16}.Layout),
				layout.Rigid(small(a.theme, show, "Show downloads", false)),
			)
		})
	})
}

// jobsInOrder starts with what is happening, then what waits in its turn, then
// what is done, the newest first. A row can take itself out of a.jobs while the
// list is drawn, so this is a copy.
func (a *App) jobsInOrder() []*job {
	out := slices.Clone(a.jobs)
	slices.Reverse(out)
	rank := map[jobState]int{jobRunning: 0, jobWaiting: 1, jobDone: 2, jobFailed: 2}
	slices.SortStableFunc(out, func(x, y *job) int {
		if x.state == jobWaiting && y.state == jobWaiting {
			return slices.Index(a.jobs, x) - slices.Index(a.jobs, y)
		}
		return rank[x.state] - rank[y.state]
	})
	return out
}

// downloadsPage lists every change asked for since the window opened.
func (a *App) downloadsPage(gtx layout.Context) layout.Dimensions {
	if len(a.jobs) == 0 {
		return a.headedEmpty(gtx, pageFacts{}, "Nothing is downloading", "What you install, update or remove appears here while it happens.")
	}
	facts := pageFacts{count: plural(len(a.jobs), "item")}
	if n := a.activeJobs(); n > 0 {
		facts.count = fmt.Sprintf("%d still to do", n)
	}
	jobs := a.jobsInOrder()
	return a.headed(gtx, &a.list, facts, len(jobs), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.jobRow(gtx, jobs[i]) })
	})
}

func (a *App) jobRow(gtx layout.Context, j *job) layout.Dimensions {
	open, act := a.desktopPlaque("job-open:"+j.key), a.desktopPlaque("job-act:"+j.key)
	action, do := "", func() {}
	switch {
	case j.state == jobWaiting:
		action, do = "Cancel", func() { a.dropJob(j) }
	case j.state == jobFailed:
		action, do = "Try again", func() {
			if j.plan != nil {
				a.execute(*j.app, *j.plan)
				return
			}
			again := &job{key: j.key, name: j.name, verb: j.verb, lane: j.lane, entry: j.entry, run: j.run}
			a.addJob(again)
		}
	case j.state == jobDone && j.verb == "install" && j.entry != nil && desktopcatalog.CanApply(*j.entry):
		action, do = "Apply", func() { a.applyDesktop(*j.entry) }
	}
	if act.Clicked(gtx) {
		do()
		gtx.Execute(op.InvalidateCmd{})
	}
	if open.Clicked(gtx) {
		if j.entry != nil {
			a.openDesktopEntry(*j.entry, gtx.Now)
		} else {
			a.openDetail(*j.app)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	ink := colors.subtle
	if j.state == jobFailed {
		ink = colors.bad
	}
	return panel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(96), gtx.Dp(54))
				gtx.Constraints = layout.Exact(size)
				if j.entry == nil {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, *j.app, 48) })
				}
				return surface(gtx, colors.surface2, color.NRGBA{}, choose(engraved(), 6, sharedTheme.Spec().Corner.Tile), func(gtx layout.Context) layout.Dimensions {
					return a.cardPicture(gtx, *j.entry, size)
				})
			}),
			layout.Rigid(layout.Spacer{Width: 16}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(heading(a.theme, 15, j.name, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 3}.Layout),
					layout.Rigid(label(a.theme, 12, a.jobText(j), ink).Layout),
				}
				if j.active() {
					children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.jobBar(gtx, j) }))
				}
				if j.state == jobFailed {
					children = append(children, layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(label(a.theme, 12, transactionError(j.err, j.output), colors.subtle).Layout))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			layout.Rigid(layout.Spacer{Width: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if action == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 8}.Layout(gtx, small(a.theme, act, action, false))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				semantic.DescriptionOp(j.name).Add(gtx.Ops)
				return small(a.theme, open, "View", false)(gtx)
			}),
		)
	})
}

func previewBuild() bool { return os.Getenv("RYOSTORE_APP_PREVIEW") == "1" }

func (a *App) desktopJob(e desktopcatalog.Entry, verb string, run func(context.Context) error) {
	a.addJob(&job{key: e.ID(), name: e.Name, verb: verb, lane: laneDesktop, entry: &e, run: func(ctx context.Context) (string, error) { return "", run(ctx) }})
}

func (a *App) installDesktop(e desktopcatalog.Entry) {
	a.desktopJob(e, choose(a.cardAction(e) == cardUpdate, "update", "install"), func(ctx context.Context) error { return desktopcatalog.Install(ctx, e) })
}

// Applying and removing read the receipts when their turn comes: a job before
// them may have changed those.
func receiptsNow() []desktopcatalog.Receipt {
	receipts, _ := desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	return receipts
}

func (a *App) applyDesktop(e desktopcatalog.Entry) {
	a.desktopJob(e, "apply", func(ctx context.Context) error { return desktopcatalog.Apply(ctx, e, receiptsNow()) })
}

func (a *App) removeDesktop(e desktopcatalog.Entry) {
	a.desktopJob(e, "remove", func(ctx context.Context) error { return desktopcatalog.Remove(ctx, e, receiptsNow()) })
}

func (a *App) execute(item model.Application, plan provider.Plan) {
	if plan.Operation != provider.Remove && !a.variantEnabled(plan.Variant) {
		a.notice(time.Now(), "This source is turned off in Settings.", "", nil)
		return
	}
	a.addJob(&job{key: item.ID, name: item.Name, verb: string(plan.Operation), lane: laneOf(plan), app: &item, plan: &plan, run: func(ctx context.Context) (string, error) {
		if previewBuild() {
			return "", errors.New("software changes are disabled in the preview build")
		}
		todo := plan
		if backend, ok := a.service.Backend(plan.Variant.Kind); ok && laneOf(plan) == laneSystem {
			// the change before this one may have set up what this one needs
			if again, err := backend.Plan(item, plan.Distro, plan.Variant, plan.Operation); err == nil {
				todo = again
			}
		}
		return a.service.Execute(ctx, todo)
	}})
}
