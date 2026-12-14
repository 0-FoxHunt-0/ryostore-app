package ui

import (
	"image/color"
	"math"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithictheme "github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

type palette struct {
	bg        color.NRGBA
	rail      color.NRGBA
	surface   color.NRGBA
	surface2  color.NRGBA
	raised    color.NRGBA
	line      color.NRGBA
	strong    color.NRGBA
	bright    color.NRGBA
	cream     color.NRGBA
	subtle    color.NRGBA
	dim       color.NRGBA
	faint     color.NRGBA
	bone      color.NRGBA
	inkOnBone color.NRGBA
	accent    color.NRGBA
	accentInk color.NRGBA
	gold      color.NRGBA
	ok        color.NRGBA
	bad       color.NRGBA
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = appShaper
	th.Palette.Bg = colors.bg
	th.Palette.Fg = colors.bright
	th.Palette.ContrastBg = colors.bone
	th.Palette.ContrastFg = selectedInk()
	th.Face = font.Typeface("Geologica")
	th.TextSize = unit.Sp(14)
	return th
}

func hex(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func withAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}

func selectedInk() color.NRGBA {
	return contrastInk(colors.bone)
}

func contrastInk(bg color.NRGBA) color.NRGBA {
	dark := hex(0x0d0d0f)
	light := hex(0xf4f2ed)
	if contrastRatio(dark, bg) >= contrastRatio(light, bg) {
		return dark
	}
	return light
}

func contrastRatio(a, b color.NRGBA) float64 {
	la := relativeLuminance(a)
	lb := relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relativeLuminance(c color.NRGBA) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

func roundedBackground(gtx layout.Context, bg color.NRGBA, content layout.Widget) layout.Dimensions {
	return cutPanel(gtx, bg, color.NRGBA{}, 8, content)
}

func boxed(gtx layout.Context, bg, border color.NRGBA, inset unit.Dp, content layout.Widget) layout.Dimensions {
	return cutPanel(gtx, bg, border, 8, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(inset).Layout(gtx, content)
	})
}

// engraved reports whether the look in use wears Lithic's ornaments and its own
// sizes. The other styles take every size, corner and paint from their files.
func engraved() bool { return sharedTheme.Spec().Look.Engraved }

// caps writes Lithic's capitals; the other styles read as plain sentences.
func caps(text string) string {
	if engraved() {
		return strings.ToUpper(text)
	}
	return text
}

// typeAs sets a label in one of the style's type roles.
func typeAs(l material.LabelStyle, role lithictheme.TextStyle) material.LabelStyle {
	l.Font, l.TextSize, l.LineHeight = role.Face, role.Size, role.Line
	return l
}

func label(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := material.Label(th, size, text)
	style.Color = c
	if engraved() {
		return style
	}
	t := sharedTheme.T
	switch {
	case size >= 17:
		return typeAs(style, t.Title)
	case size >= 16:
		return typeAs(style, t.Proof)
	case size >= 13:
		return typeAs(style, t.Body)
	default:
		return typeAs(style, t.Caption)
	}
}

// heading is the display face of a title: the page's, a section's or a card's.
func heading(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	l := label(th, size, text, c)
	if engraved() {
		l.Font.Typeface = "Geologica"
		l.Font.Weight = font.SemiBold
		return l
	}
	t := sharedTheme.T
	switch {
	case size >= 34:
		return typeAs(l, t.Name)
	case size >= 28:
		return typeAs(l, t.Sentence)
	case size >= 18:
		return typeAs(l, t.Section)
	default:
		return typeAs(l, t.Title)
	}
}

func mediumLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	if !engraved() {
		return typeAs(style, sharedTheme.T.Label)
	}
	style.Font.Weight = font.Medium
	return style
}

func jpLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Typeface = font.Typeface("Noto Sans CJK JP")
	return style
}

// monoLabel is Lithic's instrument lettering; only code is monospaced elsewhere.
func monoLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	if !engraved() {
		return style
	}
	style.Font = sharedTheme.T.Mono.Face
	style.Font.Weight = font.Normal
	return style
}

func monoMediumLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := monoLabel(th, size, text, c)
	if engraved() {
		style.Font.Weight = font.SemiBold
	}
	return style
}

func button(th *material.Theme, plaque *kit.Plaque, text string, primary bool) marketButton {
	return marketButton{theme: th, plaque: plaque, text: text, primary: primary, Inset: layout.Inset{Top: 10, Bottom: 10, Left: 18, Right: 18}}
}

// small is button at the height of a row or a card.
func small(th *material.Theme, plaque *kit.Plaque, text string, primary bool) layout.Widget {
	b := button(th, plaque, text, primary)
	b.small = true
	return b.Layout
}

func blendColor(a, b color.NRGBA, t float64) color.NRGBA {
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}
