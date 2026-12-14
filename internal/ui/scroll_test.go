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
)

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
	if a.desktopSelected == "" {
		t.Fatal("a click on the highlighted creator's card did not open it")
	}
	a.navigate(viewCreators)
	frame()
	frame()
	before := a.creatorList.Position
	r.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(500, 300), Source: pointer.Mouse})
	r.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(500, 300), Source: pointer.Mouse, Scroll: f32.Pt(0, 10)})
	frame()
	frame()
	moved := (a.creatorList.Position.First-before.First)*10000 + a.creatorList.Position.Offset - before.Offset
	if moved < 10*scrollGain-2 {
		t.Fatalf("scrolled %d px for a 10 px wheel step, want about %d", moved, 10*scrollGain)
	}
}
