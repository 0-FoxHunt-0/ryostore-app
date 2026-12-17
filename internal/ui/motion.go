package ui

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// ease is the style's own curve, and took its own time: lithic is what the same
// movement takes in Lithic.
func ease(t float32) float32 { return anim.Bezier(sharedTheme.Spec().Motion.Curve, t) }

func took(lithic, own time.Duration) time.Duration {
	if engraved() {
		return lithic
	}
	return own
}

// lit reports whether the pointer or the keyboard is on click.
func lit(gtx layout.Context, click *kit.Click) bool {
	return click.Hovered() || gtx.Focused(&click.Clickable)
}

func (a *App) hoverProgress(gtx layout.Context, id string, active bool) float32 {
	if a.motionReduced() {
		if active {
			return 1
		}
		return 0
	}
	if a.cardHoverMotion == nil {
		a.cardHoverMotion = map[string]*anim.Tween{}
	}
	tw := a.cardHoverMotion[id]
	if tw == nil {
		tw = &anim.Tween{Ease: ease}
		a.cardHoverMotion[id] = tw
	}
	tw.Duration = took(180*time.Millisecond, sharedTheme.Motion.HoverIn)
	target := float32(0)
	if active {
		target = 1
	}
	tw.Set(gtx, target)
	return tw.Value(gtx)
}

// hoverLift answers the pointer on a card that is one button. Lithic raises the
// card; the other styles wash it and ring it, and it stays where it is.
func (a *App) hoverLift(gtx layout.Context, id string, click *kit.Click, content layout.Widget) layout.Dimensions {
	if click != nil && !engraved() {
		if a.cardPlanes == nil {
			a.cardPlanes = map[string]*kit.PressPlane{}
		}
		plane := a.cardPlanes[id]
		if plane == nil {
			plane = new(kit.PressPlane)
			a.cardPlanes[id] = plane
		}
		dims := content(gtx)
		bounds, corner := image.Rectangle{Max: dims.Size}, sharedTheme.Spec().Corner.Card
		// over the content, so a card that is all picture answers too
		plane.Wash(gtx, sharedTheme, click, bounds, corner, false)
		// the button clips what it holds, so the ring lies on the card's edge
		size := sharedTheme.Spec().Size
		plane.Ring(gtx, sharedTheme, click, bounds.Inset(gtx.Dp(unit.Dp(size.FocusRingGap+size.FocusRingWidth))), corner)
		return dims
	}
	if click == nil || a.motionReduced() {
		return content(gtx)
	}
	liftDP := unit.Dp(3)
	if a.view == viewDiscover {
		liftDP = 10
	}
	p := a.hoverProgress(gtx, id, lit(gtx, click))
	lift := int(float32(gtx.Dp(liftDP))*p + 0.5)
	return layout.Inset{Top: liftDP}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer op.Offset(image.Pt(0, -lift)).Push(gtx.Ops).Pop()
		return content(gtx)
	})
}

func (a *App) setGalleryIndex(next, count int, now time.Time) {
	if count <= 0 {
		return
	}
	wrapped := (next%count + count) % count
	if wrapped == a.galleryIndex {
		return
	}
	dir := 1
	if next < a.galleryIndex {
		dir = -1
	}
	a.galleryFrom = a.galleryIndex
	a.galleryDir = dir
	a.galleryIndex = wrapped
	a.galleryMotionStart = now
	if a.motionReduced() {
		a.galleryMotionStart = time.Time{}
	}
}

func (a *App) gallerySlide(gtx layout.Context, from, to layout.Widget) layout.Dimensions {
	if a.motionReduced() || a.galleryMotionStart.IsZero() {
		return to(gtx)
	}
	progress := float32(gtx.Now.Sub(a.galleryMotionStart)) / float32(took(280*time.Millisecond, sharedTheme.Spec().Motion.Spatial))
	if progress >= 1 {
		a.galleryMotionStart = time.Time{}
		return to(gtx)
	}
	progress = max(0, progress)
	v := ease(progress)
	dir := a.galleryDir
	if dir == 0 {
		dir = 1
	}
	shift := gtx.Dp(28)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()

	// Outgoing slide
	if from != nil {
		outX := -dir * int(float32(shift)*v)
		func() {
			defer paint.PushOpacity(gtx.Ops, 1-v).Pop()
			defer op.Offset(image.Pt(outX, 0)).Push(gtx.Ops).Pop()
			from(gtx)
		}()
	}

	// Incoming slide
	inX := dir * int(float32(shift)*(1-v))
	var dims layout.Dimensions
	func() {
		defer paint.PushOpacity(gtx.Ops, v).Pop()
		defer op.Offset(image.Pt(inX, 0)).Push(gtx.Ops).Pop()
		dims = to(gtx)
	}()
	gtx.Execute(op.InvalidateCmd{})
	return dims
}

func (a *App) staggerReveal(gtx layout.Context, start time.Time, order int, fromX, fromY unit.Dp, duration, stagger time.Duration, content layout.Widget) layout.Dimensions {
	if a.motionReduced() || start.IsZero() || order < 0 || order > 8 || duration <= 0 {
		return content(gtx)
	}
	if !engraved() {
		// the page moves as one; only Lithic lays its cards down in turn
		order, duration = 0, sharedTheme.Spec().Motion.Spatial
	}
	begin := start.Add(time.Duration(order) * stagger)
	if gtx.Now.Before(begin) {
		defer paint.PushOpacity(gtx.Ops, 0).Pop()
		gtx.Execute(op.InvalidateCmd{At: begin})
		return content(gtx)
	}
	progress := float32(gtx.Now.Sub(begin)) / float32(duration)
	if progress >= 1 {
		return content(gtx)
	}
	v := ease(progress)
	opVal := anim.EaseOutCubic(progress)
	dx := int(float32(gtx.Dp(fromX)) * (1 - v))
	dy := int(float32(gtx.Dp(fromY)) * (1 - v))
	defer paint.PushOpacity(gtx.Ops, opVal).Pop()
	defer op.Offset(image.Pt(dx, dy)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{})
	return content(gtx)
}
