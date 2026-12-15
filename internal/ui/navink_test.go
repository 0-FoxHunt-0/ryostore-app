package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// A sidebar row's state layer and ripple take the row's own ink, onSecondaryContainer on the
// chosen row's indicator, as Material's navigation drawer does; they took onSurface.
func TestNavRowsLayerTheirOwnInk(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku","design":"material"}}`)
	f.wear()
	a := &App{theme: newTheme()}
	spec := sharedTheme.Spec()
	for _, selected := range []bool{false, true} {
		var click kit.Click
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(280, 56))}
		a.navRow(gtx, &click, navRowSpec{id: viewDiscover, title: "Discover", selected: selected})
		want := sharedTheme.R.Paint(spec.Paint.NavInk)
		if selected {
			want = sharedTheme.R.Paint(spec.Paint.NavOnInk)
		}
		if got := a.cardPlanes["nav:"+viewDiscover].Ink; got != want {
			t.Errorf("selected %v: layer ink = %v, want %v", selected, got, want)
		}
	}
}
