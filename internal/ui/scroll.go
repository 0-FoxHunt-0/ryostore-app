package ui

import (
	"image"
	"math"
	"os"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Lithic RowList maps discrete wheel notches to SizeRowListWheelNotch (120dp)
// so a wheel click moves as far as in Settings. See docs/lithic kit/rowlist.go
// mapRowListScroll. A trackpad gets scrollTrackpadGain on top of 1:1, which
// feels slow on a laptop.
const (
	scrollNotchWayland   = 150
	scrollNotchX11       = 10
	scrollNotchTolerance = .5
	scrollTrackpadGain   = 1.5
)

var scrollOnX11 = os.Getenv("WAYLAND_DISPLAY") == ""

// mapScrollDelta converts a Gio scroll delta into list offset pixels using the
// Lithic notch policy. Discrete notches land at SizeRowListWheelNotch dp;
// continuous motion (trackpad) moves scrollTrackpadGain dp per unit.
func mapScrollDelta(delta, pixelsPerDP float32, x11 bool) float32 {
	notchSize := float32(scrollNotchWayland)
	if x11 {
		notchSize = scrollNotchX11
	}
	notches := float32(math.Round(float64(delta / notchSize)))
	if notches != 0 && float32(math.Abs(float64(delta-notches*notchSize))) <= scrollNotchTolerance {
		return notches * float32(tokens.SizeRowListWheelNotch) * pixelsPerDP
	}
	return delta * pixelsPerDP * scrollTrackpadGain
}

// scrollList lays out a vertical list with Lithic-aligned wheel travel. A
// pass-through handler over the list takes the wheel events (its range is
// unbounded, so the list's own gesture gets none) and moves the offset
// itself; presses and clicks pass through to the widgets beneath.
func (a *App) scrollList(gtx layout.Context, l *layout.List, n int, w layout.ListElement) layout.Dimensions {
	if l.Axis == layout.Vertical {
		moved := 0
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
				moved += int(math.Round(float64(mapScrollDelta(e.Scroll.Y, gtx.Metric.PxPerDp, scrollOnX11))))
			}
		}
		if moved != 0 {
			l.Position.Offset += moved
			l.Position.BeforeEnd = true
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	dims := l.Layout(gtx, n, w)
	if l.Axis == layout.Vertical {
		// pass-through: the list's own gesture keeps the wheel and every press
		// and click reaches the widgets underneath
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, l)
	}
	return dims
}
