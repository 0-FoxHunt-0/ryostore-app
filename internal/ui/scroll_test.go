package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

func TestMapScrollDeltaLithicNotch(t *testing.T) {
	// Discrete Wayland notch (~150) → 120dp.
	got := mapScrollDelta(150, 1, false)
	want := float32(tokens.SizeRowListWheelNotch)
	if got != want {
		t.Fatalf("wayland notch = %v, want %v", got, want)
	}
	// Continuous trackpad deltas stay 1:1 in dp.
	if got := mapScrollDelta(10, 1, false); got != 10 {
		t.Fatalf("trackpad = %v, want 10", got)
	}
	if got := mapScrollDelta(10, 1.25, false); got != 12.5 {
		t.Fatalf("trackpad scaled = %v, want 12.5", got)
	}
	// X11 discrete notch is 10 units.
	if got := mapScrollDelta(10, 1, true); got != want {
		t.Fatalf("x11 notch = %v, want %v", got, want)
	}
}

func TestListsClickableAndScrollFast(t *testing.T) {
	a := storefrontFixture(t)
	entries, _ := desktopcatalog.Load()
	a.desktopEntries = entries
	a.view = viewCreators
	var r input.Router
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 700)), Source: r.Source()}
		a.creatorPage(gtx)
		r.Frame(&ops)
	}
	frame()
	frame()
	pt := f32.Pt(100, 250)
	r.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse})
	r.Queue(pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	frame()
	r.Queue(pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse})
	frame()
	frame()
	if a.creatorSelected == "" {
		t.Fatal("a click on a creator's box did not open their page")
	}
	a.navigate(viewCreators)
	frame()
	frame()
	before := a.creatorList.Position
	r.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(500, 300), Source: pointer.Mouse})
	// Continuous 10px step maps 1:1 under Lithic (not a discrete notch).
	// Notch mapping is covered by TestMapScrollDeltaLithicNotch; this list may
	// be too short in CI for a full 120dp notch travel to show up in Position.
	r.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(500, 300), Source: pointer.Mouse, Scroll: f32.Pt(0, 10)})
	frame()
	frame()
	moved := (a.creatorList.Position.First-before.First)*10000 + a.creatorList.Position.Offset - before.Offset
	if moved < 8 {
		t.Fatalf("scrolled %d px for a 10 px wheel step, want about 10", moved)
	}
}
