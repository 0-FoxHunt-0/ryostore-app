package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	lithictheme "github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// desktopLook is the look the Ryoku desktop asks for: its design, its colours
// (Ryoku's own or the wallpaper's), light or dark, contrast, tint, reduced
// motion and gloss. Ryostore keeps no choice of its own: it reads the look
// from the desktop's files and replaces it, on the window's goroutine, whenever
// they change (see watchTheme).
var desktopLook = lithicpalette.ReadDesktop()
var sharedTheme = lithictheme.NewFor(desktopLook, lithictheme.WithShaper(appShaper))
var colors = paletteFor(desktopLook)

// paletteFor maps the roles a look wears onto the application's palette. The
// planes come from the design, so each style layers them its own way.
func paletteFor(d lithicpalette.Desktop) palette {
	r := d.Roles
	planes := r.Planes(d.Design)
	faint := r.Fg3
	if design.For(d.Design).Look.Layer {
		// the faintest ink is too weak for small text on a tonal card
		faint = r.Fg2
	}
	return palette{
		bg: planes.Pane, rail: planes.Side, surface: planes.Card, surface2: r.Stone3,
		raised: r.Stone4, line: r.Vein, strong: r.Edge,
		bright: r.Fg, cream: r.Fg, subtle: r.Fg2, dim: faint, faint: faint,
		bone: r.Sel, inkOnBone: r.OnSel, accent: r.Sel, accentInk: r.OnSel,
		gold: r.Gold, ok: r.Jade, bad: r.Jasper,
	}
}

// applyDesktop makes d the look in use. It replaces the shared Lithic theme and
// the palette together, so a change of design, colours, mode, contrast or tint
// reaches every surface on the next frame. Call it only from the window's
// goroutine.
func applyDesktop(d lithicpalette.Desktop) {
	desktopLook = d
	sharedTheme = lithictheme.NewFor(d, lithictheme.WithShaper(appShaper))
	colors = paletteFor(d)
}

func (a *App) motionReduced() bool {
	return a.reducedMotion.Value || desktopLook.ReduceMotion
}

func (a *App) syncMotion() { anim.SetReduce(a.motionReduced()) }

func cutPanel(gtx layout.Context, bg, border color.NRGBA, cut unit.Dp, content layout.Widget) layout.Dimensions {
	return outlinedSurface(gtx, bg, border, cut, content)
}

func artClip(gtx layout.Context, size image.Point) clip.Op {
	corner := float32(8)
	if !engraved() {
		corner = sharedTheme.Spec().Corner.Tile
	}
	return partClip(gtx, image.Rectangle{Max: size}, corner)
}
