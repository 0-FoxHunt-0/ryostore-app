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

func TestCreatorFilterChipsFilter(t *testing.T) {
	a := storefrontFixture(t)
	entries, _ := desktopcatalog.Load()
	a.desktopEntries = entries
	a.view = viewCreators
	a.creatorSelected, a.creatorName = "aethctl", "aethctl"
	var r input.Router
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 700)), Source: r.Source()}
		a.creatorPage(gtx)
		r.Frame(&ops)
	}
	frame()
	frame()
	for y := 100; y < 200; y += 10 {
		a.creatorFilter = ""
		pt := f32.Pt(150, float32(y))
		r.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse})
		r.Queue(pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
		frame()
		r.Queue(pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse})
		frame()
		frame()
		if a.creatorFilter == "apps" {
			return
		}
	}
	t.Fatal("clicking the Apps chip did not filter")
}
