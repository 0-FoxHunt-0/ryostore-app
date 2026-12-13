package ui

import (
	"time"
)

// Hyprland pings every ~1.5s and shows ANR after misc:anr_missed_pings (default 5).
// Gio answers xdg_wm_base.ping only while the UI goroutine is inside Event() and
// draining the display. A mapped but unfocused window can stop requesting frames
// (Lithic Ambient is off), and a long layout or sync job between Event() calls
// misses those pings. A one-second Invalidate while unfocused keeps the loop
// waking so Wayland events, including pongs, keep flowing.
const unfocusedHeartbeat = time.Second

func (a *App) startUnfocusedHeartbeat() (stop func()) {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(unfocusedHeartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if a.windowFocused.Load() {
					continue
				}
				if a.win == nil {
					continue
				}
				a.win.Invalidate()
			}
		}
	}()
	return func() { close(done) }
}
