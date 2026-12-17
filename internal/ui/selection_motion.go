package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type spanSelection struct {
	start              time.Time
	fromStart, fromEnd float32
	startPos, endPos   float32
	ready              bool
}

func (s *spanSelection) sample(now time.Time) (float32, float32, bool) {
	if s.start.IsZero() {
		return s.startPos, s.endPos, false
	}
	t := float32(now.Sub(s.start)) / float32(took(360*time.Millisecond, sharedTheme.Spec().Motion.Glide))
	if t >= 1 {
		return s.startPos, s.endPos, false
	}
	lead := ease(max(0, min(1, t/0.72)))
	tail := ease(max(0, min(1, (t-0.16)/0.84)))
	if s.startPos < s.fromStart {
		lead, tail = tail, lead
	}
	return s.fromStart + (s.startPos-s.fromStart)*tail, s.fromEnd + (s.endPos-s.fromEnd)*lead, true
}

func (s *spanSelection) target(now time.Time, startPos, endPos float32, reduce bool) {
	if !s.ready || reduce {
		s.ready = true
		s.startPos, s.endPos = startPos, endPos
		s.start = time.Time{}
		return
	}
	if s.startPos == startPos && s.endPos == endPos {
		return
	}
	s.fromStart, s.fromEnd, _ = s.sample(now)
	s.startPos, s.endPos = startPos, endPos
	s.start = now
}

type railSelection struct {
	spanSelection
}

func (s *railSelection) draw(gtx layout.Context, left int, top, bottom float32, offset int, reduce bool) {
	s.target(gtx.Now, top, bottom, reduce)
	a, b, moving := s.sample(gtx.Now)
	a -= float32(offset)
	b -= float32(offset)
	if !engraved() {
		drawNavMark(gtx, image.Rect(0, int(a), gtx.Constraints.Min.X, int(b)))
		if moving {
			gtx.Execute(op.InvalidateCmd{})
		}
		return
	}
	defer op.Offset(image.Pt(left, 0)).Push(gtx.Ops).Pop()
	w := float32(gtx.Constraints.Min.X - left)
	cut := float32(gtx.Dp(8))
	ink := blendColor(colors.rail, colors.accent, 0.15)
	if !moving {
		kit.Fill(gtx, sharedTheme, image.Rect(0, int(a), int(w), int(b)), int(cut), ink)
	} else {
		bow := min(cut*0.65, max(0, b-a-(bottom-top))*0.08)
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(cut, a))
		p.LineTo(f32.Pt(w-cut, a))
		p.QuadTo(f32.Pt(w, a), f32.Pt(w-bow, a+cut))
		p.QuadTo(f32.Pt(w+bow, (a+b)/2), f32.Pt(w-bow, b-cut))
		p.QuadTo(f32.Pt(w, b), f32.Pt(w-cut, b))
		p.LineTo(f32.Pt(cut, b))
		p.QuadTo(f32.Pt(0, b), f32.Pt(bow, b-cut))
		p.QuadTo(f32.Pt(-bow, (a+b)/2), f32.Pt(bow, a+cut))
		p.QuadTo(f32.Pt(0, a), f32.Pt(cut, a))
		p.Close()
		paint.FillShape(gtx.Ops, ink, clip.Outline{Path: p.End()}.Op())
	}
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	}
}

type tabSelection struct {
	spanSelection
}

func (s *tabSelection) draw(gtx layout.Context, left, right float32, height int, reduce bool) {
	s.target(gtx.Now, left, right, reduce)
	a, b, moving := s.sample(gtx.Now)
	bounds := image.Rect(int(a), 0, int(b), height)
	cut := min(gtx.Dp(6), min(bounds.Dx(), bounds.Dy())/2)
	fill := blendColor(colors.surface2, colors.accent, 0.18)
	kit.Fill(gtx, sharedTheme, bounds, cut, fill)
	kit.Stroke(gtx, sharedTheme, bounds, cut, max(1, gtx.Dp(1)), colors.accent)
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	}
}
