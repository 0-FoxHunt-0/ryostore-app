package ui

import (
	"image"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

type marketButton struct {
	theme   *material.Theme
	plaque  *kit.Plaque
	text    string
	primary bool
	// quiet is for a state that asks for nothing
	quiet bool
	// small is the height of a button in a row or a card; Lithic has one height
	small bool
	// busy turns the button into its own progress mark outside Lithic
	busy  bool
	Inset layout.Inset
}
type buttonMotion struct{ press, hover anim.Tween }

var buttonMotions = map[*widget.Clickable]*buttonMotion{}

var iconBack, iconOpenLink = kit.Icon(symbols.ArrowBack), kit.Icon(symbols.OpenInNew)

// plaqueFace turns the arrow Lithic prints in a button's words into an icon.
func plaqueFace(text string) (string, *widget.Icon) {
	if words, ok := strings.CutPrefix(text, "←"); ok {
		return strings.TrimSpace(words), iconBack
	}
	if words, ok := strings.CutSuffix(text, "↗"); ok {
		return strings.TrimSpace(words), iconOpenLink
	}
	return text, nil
}

func (b marketButton) Layout(gtx layout.Context) layout.Dimensions {
	if !engraved() {
		p := b.plaque
		p.Label, p.Icon = plaqueFace(b.text)
		p.Kind, p.Small, p.Busy = kit.PlaqueTonal, b.small, b.busy
		if paint := &sharedTheme.Spec().Paint; b.primary {
			p.Kind = kit.PlaqueGold
		} else if b.quiet {
			p.Kind = kit.PlaqueQuiet
		} else if sharedTheme.R.Paint(paint.ButtonTonal) == sharedTheme.R.Paint(paint.Card) {
			// the card's own tone would leave the button without an edge on it
			p.Kind = kit.PlaqueLine
		}
		return p.Layout(gtx, sharedTheme)
	}
	click := &b.plaque.Click
	m := buttonMotions[&click.Clickable]
	if m == nil {
		m = new(buttonMotion)
		buttonMotions[&click.Clickable] = m
	}
	m.press.Duration = sharedTheme.Motion.Press
	m.hover.Duration = sharedTheme.Motion.HoverOut
	press, hover := float32(0), float32(0)
	if click.Pressed() {
		press = 1
	}
	if click.Hovered() {
		hover = 1
		m.hover.Duration = sharedTheme.Motion.HoverIn
	}
	m.press.Set(gtx, press)
	m.hover.Set(gtx, hover)
	p, h := m.press.Value(gtx), m.hover.Value(gtx)
	bg, fg := colors.surface2, colors.bright
	if b.primary {
		bg, fg = colors.accent, colors.accentInk
	} else if b.quiet {
		bg, fg = colors.surface, colors.subtle
	}
	bg = blendColor(bg, fg, float64(h)*0.09)
	border := colors.line
	if gtx.Focused(&click.Clickable) {
		border = colors.accent
	}
	if !gtx.Source.Enabled() {
		bg = colors.surface
		fg = colors.dim
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(b.text).Add(gtx.Ops)
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			cut := min(gtx.Dp(unit.Dp(8+4*p)), min(size.X, size.Y)/2)
			kit.Fill(gtx, sharedTheme, image.Rectangle{Max: size}, cut, bg)
			kit.Stroke(gtx, sharedTheme, image.Rectangle{Max: size}, cut, gtx.Dp(1), border)
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(0, int(p*float32(gtx.Dp(1))+.5))).Push(gtx.Ops).Pop()
			return b.Inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, mediumLabel(b.theme, 13, b.text, fg).Layout)
			})
		})
	})
}
