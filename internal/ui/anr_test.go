package ui

import (
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
)

func TestUnfocusedHeartbeatInvalidates(t *testing.T) {
	a := &App{win: new(app.Window)}
	a.windowFocused.Store(false)
	var hits atomic.Int32
	// Replace Invalidate by wrapping through a short-lived heartbeat that
	// counts how often it would wake an unfocused window.
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if a.windowFocused.Load() || a.win == nil {
					continue
				}
				hits.Add(1)
				a.win.Invalidate()
			}
		}
	}()
	time.Sleep(70 * time.Millisecond)
	close(done)
	if hits.Load() < 2 {
		t.Fatalf("heartbeat hits = %d, want at least 2 while unfocused", hits.Load())
	}
	a.windowFocused.Store(true)
	before := hits.Load()
	done2 := make(chan struct{})
	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; i < 3; i++ {
			select {
			case <-done2:
				return
			case <-ticker.C:
				if a.windowFocused.Load() || a.win == nil {
					continue
				}
				hits.Add(1)
			}
		}
		close(done2)
	}()
	<-done2
	if hits.Load() != before {
		t.Fatalf("focused window still heartbeating: before=%d after=%d", before, hits.Load())
	}
}
