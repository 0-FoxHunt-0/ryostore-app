package ui

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

type installCountState struct {
	enabled bool
	totals  map[string]int64
	next    time.Time
	checkAt time.Time
	cancel  context.CancelFunc
	pending <-chan map[string]int64
}

func (s *installCountState) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.enabled = false
	s.totals = nil
	s.next = time.Time{}
}

// State belongs to the window. Keep a cancelled request's channel until it
// returns so toggling sharing off and back on cannot start overlapping requests.
func (s *installCountState) receive() {
	select {
	case totals := <-s.pending:
		s.pending = nil
		if s.cancel != nil {
			s.cancel = nil
			s.totals = totals
		}
	default:
	}
}

// Run after input so turning sharing off cancels a report due on this frame.
func (a *App) pollInstallCounts(gtx layout.Context) {
	s := &a.counts
	if a.win == nil || previewBuild() {
		return
	}
	// Desktop Settings can change the same preference while this window is open.
	if !gtx.Now.Before(s.checkAt) {
		s.checkAt = gtx.Now.Add(3 * time.Second)
		if installcounts.Enabled() != s.enabled {
			a.loadInstallCounts()
		}
	}
	if !s.enabled || s.pending != nil {
		return
	}
	if !gtx.Now.Before(s.next) {
		if !installcounts.Enabled() {
			s.stop()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		done := make(chan map[string]int64, 1)
		s.next, s.cancel, s.pending = gtx.Now.Add(15*time.Minute), cancel, done
		go func() {
			defer cancel()
			totals, _ := installcounts.Sync(ctx) // Sync returns the saved counts when offline.
			done <- totals
			a.redraw()
		}()
	}
	gtx.Execute(op.InvalidateCmd{At: s.next})
}

func (a *App) loadInstallCounts() {
	if a.win == nil || previewBuild() {
		return
	}
	if !installcounts.Enabled() {
		a.counts.stop()
		return
	}
	a.counts.enabled = true
	a.counts.totals = installcounts.Available()
}

func (a *App) reportedInstalls(e desktopcatalog.Entry) string {
	if !a.counts.enabled || e.Part != "" {
		return ""
	}
	category := e.ProductCategory()
	if base := e.Release.StoreBase; base != "" {
		if !storeorigin.IsOfficialURL(base) {
			return ""
		}
		if storeorigin.BaseURL(base) == storeorigin.OldBase && category != "lockscreens" && category != "fastfetch" {
			return ""
		}
	}
	n := a.counts.totals[category+"/"+e.Release.ID]
	if n < 5 {
		return ""
	}
	return formatCount(int(n-n%5)) + "+"
}

func (a *App) shareInstallCounts(now time.Time, on bool) {
	if !on {
		a.counts.stop()
	}
	if err := installcounts.SetEnabled(on); err != nil {
		a.counts.enabled = installcounts.Enabled()
		a.notify(now, "Could not save the install count preference. Please try again.", nil)
		return
	}
	a.counts.enabled = on
	if on {
		a.notify(now, "Install count sharing is on", func() { a.shareInstallCounts(time.Now(), false) })
	} else {
		a.notify(now, "Sharing is off. Pending reports and the local log were deleted.", nil)
	}
}

func (a *App) settingsPrivacy(gtx layout.Context, th *theme.Theme, index, total int) layout.Dimensions {
	s := &a.settings
	return settingsSection(gtx, th, "Privacy", index, total,
		func(gtx layout.Context) layout.Dimensions {
			spec := switchSpec{
				title:  "Share install counts",
				detail: "Across Ryoku Settings, Store and CLI, only new installs count. After 1–6 hours Ryostore sends Ryoku the item ID and a random one-use code. No account needed. Turning this off deletes pending reports and the local log.",
				on:     a.counts.enabled,
				first:  true,
			}
			if previewBuild() {
				spec.unavailable = "Sharing is disabled in this preview"
			}
			row := &s.rows[rowSharing]
			row.NoReset = true
			dims, event := switchRow(gtx, th, row, &s.sharing, spec)
			if event.changed && spec.unavailable == "" {
				a.shareInstallCounts(gtx.Now, event.on)
				gtx.Execute(op.InvalidateCmd{})
			}
			return dims
		},
		func(gtx layout.Context) layout.Dimensions {
			row := &s.rows[rowInstallLog]
			row.Title, row.Last, row.NoReset = "Local report log", true, true
			row.Detail = "Review pending and sent reports from the last seven days"
			row.Unavailable = choose(a.counts.enabled, "", "Available when sharing is on")
			s.viewLog.Label, s.viewLog.Kind, s.viewLog.Small = "View log", kit.PlaqueLine, true
			if s.viewLog.Clicked(gtx) && a.counts.enabled && !previewBuild() {
				path := installcounts.LogPath()
				info, err := os.Lstat(path)
				safe := err == nil && filepath.IsAbs(path) && info.Mode().IsRegular() && info.Mode().Perm()&0111 == 0
				if !safe || startDetached("xdg-open", path) != nil {
					a.notify(gtx.Now, "Could not open the local report log.", nil)
				}
			}
			return row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.viewLog.Layout(gtx, th) })
		})
}
