package ui

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// heldJob runs until its end is sent.
func heldJob(key, lane string) (*job, chan error) {
	end := make(chan error, 1)
	return &job{key: key, name: key, verb: "install", lane: lane, entry: &desktopcatalog.Entry{Name: key}, run: func(context.Context) (string, error) { return "what it printed", <-end }}, end
}

func (a *App) settle(t *testing.T, j *job) {
	t.Helper()
	for range 500 {
		a.consumeJobs()
		if !j.active() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("%s never finished", j.key)
}

func states(a *App) (out []jobState) {
	for _, j := range a.jobs {
		out = append(out, j.state)
	}
	return
}

func TestSeveralChangesAtOnce(t *testing.T) {
	a := treeFixture(t)
	flatpak := string(model.ProviderFlatpak)
	var jobs []*job
	var ends []chan error
	for _, spec := range [][2]string{{"shell", laneDesktop}, {"bar", laneDesktop}, {"f1", flatpak}, {"f2", flatpak}, {"f3", flatpak}, {"f4", flatpak}, {"n1", "nix"}} {
		j, end := heldJob(spec[0], spec[1])
		jobs, ends = append(jobs, j), append(ends, end)
		a.addJob(j)
	}
	if got, want := states(a), []jobState{jobRunning, jobWaiting, jobRunning, jobRunning, jobRunning, jobWaiting, jobRunning}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	again, _ := heldJob("bar", laneDesktop)
	a.addJob(again)
	if len(a.jobs) != 7 || a.activeJob("bar") != jobs[1] {
		t.Fatal("pressing twice lined it up twice")
	}
	ends[0] <- nil
	a.settle(t, jobs[0])
	if jobs[1].state != jobRunning || jobs[0].state != jobDone {
		t.Fatalf("after the first: %v", states(a))
	}
	// a failure does not hold up the rest, and can be tried again
	ends[2] <- errors.New("no space left")
	a.settle(t, jobs[2])
	if jobs[2].state != jobFailed || jobs[5].state != jobRunning || a.activeJobs() != 5 {
		t.Fatalf("after the failure: %v", states(a))
	}
	for _, i := range []int{1, 3, 4, 5, 6} {
		ends[i] <- nil
		a.settle(t, jobs[i])
	}

	a.navigate(viewDownloads)
	w := newStoreWindow(a, image.Pt(1280, 1400))
	if said := w.labels(); !strings.Contains(said, "no space left") || !strings.Contains(said, "what it printed") {
		t.Error("the page does not say why it failed")
	}
	w.click(t, "Try again")
	if j := a.jobFor("f1"); j == jobs[2] || j.state != jobRunning || len(a.jobs) != 7 {
		t.Fatalf("trying again: %v", states(a))
	}
	ends[2] <- nil
	a.settle(t, a.jobFor("f1"))
}

func TestAWaitingChangeCanBeCancelled(t *testing.T) {
	a := treeFixture(t)
	first, end := heldJob("first", laneDesktop)
	second, _ := heldJob("second", laneDesktop)
	a.addJob(first)
	a.addJob(second)
	a.navigate(viewDownloads)
	w := newStoreWindow(a, image.Pt(1280, 820))
	w.click(t, "Cancel")
	if len(a.jobs) != 1 || a.jobs[0] != first {
		t.Fatalf("%v", states(a))
	}
	end <- nil
	a.settle(t, first)
}

func TestProgressInWords(t *testing.T) {
	a := treeFixture(t)
	j := &job{verb: "install", state: jobRunning, entry: &desktopcatalog.Entry{}}
	for _, tc := range []struct {
		p           desktopcatalog.Progress
		text, short string
	}{
		{desktopcatalog.Progress{}, "Installing", "Installing"},
		{desktopcatalog.Progress{Stage: "download", Done: 12_000_000, Total: 48_000_000}, "Downloading, 12 MB of 48 MB", ""},
		{desktopcatalog.Progress{Stage: "verify", Done: 1, Total: 2}, "Checking the files", ""},
	} {
		j.progress = tc.p
		if got := a.jobText(j); got != tc.text {
			t.Errorf("%+v: %q, want %q", tc.p, got, tc.text)
		}
		if got := a.jobShort(j); tc.short != "" && got != tc.short || tc.short == "" && !strings.HasSuffix(got, "%") {
			t.Errorf("%+v on a button: %q", tc.p, got)
		}
	}
}

// The button of a card gives way to the item's progress, and the foot of every
// page says what is going on.
func TestACardShowsItsProgress(t *testing.T) {
	a := treeFixture(t)
	e := wholeEntry(t, a, "glasspane")
	j, end := heldJob(e.ID(), laneDesktop)
	j.name = e.Name
	a.addJob(j)
	a.query.SetText("glasspane")
	w := newStoreWindow(a, image.Pt(1280, 820))
	if n := strings.Count(w.labels(), "Installing"); n < 2 {
		t.Errorf("the card and the strip say it %d times", n)
	}
	a.openDesktopEntry(e, time.Now())
	w.frames()
	if _, ok := w.find("Install"); ok {
		t.Error("its page still offers to install it")
	}
	a.navigate(viewDiscover)
	w.frames()
	w.click(t, "Show downloads")
	if a.view != viewDownloads {
		t.Fatalf("opened %s", a.view)
	}
	end <- nil
	a.settle(t, j)
	w.frames()
	if _, ok := w.find("Show downloads"); ok {
		t.Error("the strip stays when nothing is running")
	}
}

func TestWhatIsHappeningComesFirst(t *testing.T) {
	a := treeFixture(t)
	for _, j := range []*job{{key: "a", name: "Running", verb: "install", state: jobRunning}, {key: "b", name: "Waiting", verb: "install"}, {key: "c", name: "Old", verb: "install", state: jobDone}, {key: "d", name: "New", verb: "install", state: jobDone}} {
		j.entry = &desktopcatalog.Entry{Name: j.name}
		a.jobs = append(a.jobs, j)
	}
	var got []string
	for _, j := range a.jobsInOrder() {
		got = append(got, j.name)
	}
	if want := []string{"Running", "Waiting", "New", "Old"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if text := a.jobText(a.jobs[2]); text != "Installed" {
		t.Errorf("a finished install says %q", text)
	}
}

// One press and one question line up every update there is.
func TestUpdateAll(t *testing.T) {
	a := treeFixture(t)
	old := func(id string) desktopcatalog.Receipt {
		return desktopcatalog.Receipt{Category: "subshells", ID: id, Name: id, Version: "0.0.1", Parts: []string{"desktop"}}
	}
	a.desktopReceipts = []desktopcatalog.Receipt{old("glasspane"), old("caelestia")}
	if n := len(a.desktopUpdates()); n != 2 {
		t.Fatalf("%d updates", n)
	}
	a.navigate(viewUpdates)
	w := newStoreWindow(a, image.Pt(1280, 820))
	w.click(t, "Update all")
	if a.asking.Dialog.Open || len(a.jobs) != 2 {
		t.Fatalf("asked %v, %d jobs", a.asking.Dialog.Open, len(a.jobs))
	}
	for _, j := range a.jobs {
		a.settle(t, j)
	}
}
