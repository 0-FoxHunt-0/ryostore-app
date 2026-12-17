package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func mediaSurface(gtx layout.Context, bg, border color.NRGBA, content layout.Widget) layout.Dimensions {
	return outlinedSurface(gtx, bg, border, 8, content)
}

// outlinedSurface is a card. Lithic cuts it and takes the tones it is given; the
// other styles have one card, with their own tone, corner and edge.
func outlinedSurface(gtx layout.Context, bg, border color.NRGBA, cut unit.Dp, content layout.Widget) layout.Dimensions {
	corner := float32(cut)
	if !engraved() {
		spec := sharedTheme.Spec()
		gtx = onCard(gtx)
		corner, bg, border = spec.Corner.Card, colors.surface, sharedTheme.Paint(spec.Paint.CardStroke, colors.bg)
	}
	return surface(gtx, bg, border, corner, content)
}

// onCard tells the controls inside that they stand on a card: their see-through
// fills are worked out over it. The kit only says so from its own slab, so an
// undrawn one is asked.
func onCard(gtx layout.Context) layout.Context {
	record := op.Record(gtx.Ops)
	kit.SlabContent(gtx, sharedTheme, func(inner layout.Context) layout.Dimensions {
		gtx.Values = inner.Values
		return layout.Dimensions{}
	})
	record.Stop()
	return gtx
}

// surface fills, clips and outlines content in one of the style's corners.
func surface(gtx layout.Context, bg, border color.NRGBA, corner float32, content layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	kit.FillPart(gtx, sharedTheme, bounds, corner, bg)
	mask := partClip(gtx, bounds, corner).Push(gtx.Ops)
	call.Add(gtx.Ops)
	mask.Pop()
	if border.A != 0 {
		kit.StrokePart(gtx, sharedTheme, bounds, corner, border)
	}
	return dims
}

// partClip is the area inside a corner, so a picture keeps its holder's shape.
func partClip(gtx layout.Context, bounds image.Rectangle, corner float32) clip.Op {
	side := min(gtx.Dp(unit.Dp(corner)), min(bounds.Dx(), bounds.Dy())/2)
	if sharedTheme.Spec().Round {
		return clip.UniformRRect(bounds, side).Op(gtx.Ops)
	}
	return clip.Outline{Path: kit.Shape(gtx, sharedTheme, bounds, side, side, side, side)}.Op()
}

// cardSurface is outlinedSurface with a cut per corner (px), for the creator
// cards whose one deep foot corner is their signature in Lithic.
func cardSurface(gtx layout.Context, bg, border color.NRGBA, northwest, northeast, southeast, southwest unit.Dp, content layout.Widget) layout.Dimensions {
	if !engraved() {
		return outlinedSurface(gtx, bg, border, northwest, content)
	}
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	limit := min(dims.Size.X, dims.Size.Y) / 2
	nw, ne := min(gtx.Dp(northwest), limit), min(gtx.Dp(northeast), limit)
	se, sw := min(gtx.Dp(southeast), limit), min(gtx.Dp(southwest), limit)
	kit.FillCorners(gtx, sharedTheme, bounds, nw, ne, se, sw, bg)
	mask := clip.Outline{Path: kit.Shape(gtx, sharedTheme, bounds, nw, ne, se, sw)}.Op().Push(gtx.Ops)
	call.Add(gtx.Ops)
	mask.Pop()
	if border.A != 0 {
		kit.StrokeCorners(gtx, sharedTheme, bounds, nw, ne, se, sw, max(1, gtx.Dp(1)), border)
	}
	return dims
}

func mediaBorder() color.NRGBA {
	return blendColor(colors.surface2, colors.bright, 0.28)
}

type featherKey struct {
	ink        color.NRGBA
	start, end float64
	vertical   bool
}

var featherTextures = map[featherKey]paint.ImageOp{}

func featherOpacity(t, start, end float64) float64 {
	x := max(0, min(1, (t-start)/(end-start)))
	return 1 - x*x*(3-2*x)
}

func featherImage(key featherKey) paint.ImageOp {
	if texture, ok := featherTextures[key]; ok {
		return texture
	}
	const samples = 1024
	width, height := samples, 2
	if key.vertical {
		width, height = 2, samples
	}
	texture := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < samples; i++ {
		c := key.ink
		t := float64(i) / float64(samples-1)
		if key.vertical {
			t = 1 - t
		}
		c.A = uint8(math.Round(float64(c.A) * featherOpacity(t, key.start, key.end)))
		for j := 0; j < 2; j++ {
			if key.vertical {
				texture.SetNRGBA(j, i, c)
			} else {
				texture.SetNRGBA(i, j, c)
			}
		}
	}
	if len(featherTextures) >= 16 {
		clear(featherTextures)
	}
	result := paint.NewImageOp(texture)
	featherTextures[key] = result
	return result
}

// featherScrim draws its texture pixel for pixel before stretching it: rounded to
// a screen scale first, a texture two wide leaves a strip uncovered.
func featherScrim(gtx layout.Context, size image.Point, ink color.NRGBA, start, end float64, vertical bool) {
	if size.X <= 0 || size.Y <= 0 || start >= end {
		return
	}
	gtx.Constraints = layout.Exact(size)
	widget.Image{Src: featherImage(featherKey{ink, start, end, vertical}), Fit: widget.Fill, Scale: 1 / max(gtx.Metric.PxPerDp, 0.01)}.Layout(gtx)
}
