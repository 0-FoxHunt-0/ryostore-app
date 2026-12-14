package ui

import (
	"hash/fnv"
	"image"
	"image/color"
	"os/exec"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func creatorGitHubURL(login string) string { return "https://github.com/" + login }

// openLink hands a URL to the desktop's browser without waiting for it.
var openLink = func(url string) {
	cmd := exec.Command("xdg-open", url)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

// creatorMicrographics fills a creator's empty portrait with instrument
// marks: hatched ground, registration ticks on the four corners, a crosshair
// and a barcode read from the name so each creator's plate is its own.
func creatorMicrographics(gtx layout.Context, size image.Point, name string, ink color.NRGBA) {
	if size.X < 40 || size.Y < 40 {
		return
	}
	faint, mid := withAlpha(ink, 38), withAlpha(ink, 110)
	bounds := image.Rectangle{Max: size}
	kit.Hatch(gtx.Ops, clip.Rect(bounds).Path(), bounds, max(4, gtx.Dp(7)), 1, withAlpha(ink, 22))
	rect := func(r image.Rectangle, c color.NRGBA) { paint.FillShape(gtx.Ops, c, clip.Rect(r).Op()) }
	px := max(1, gtx.Dp(1))
	pad, arm := gtx.Dp(10), gtx.Dp(12)
	for _, sx := range []int{0, 1} {
		for _, sy := range []int{0, 1} {
			x, y := pad, pad
			dx, dy := 1, 1
			if sx == 1 {
				x, dx = size.X-pad, -1
			}
			if sy == 1 {
				y, dy = size.Y-pad, -1
			}
			rect(image.Rect(min(x, x+dx*arm), y, max(x, x+dx*arm), y+px), mid)
			rect(image.Rect(x, min(y, y+dy*arm), x+px, max(y, y+dy*arm)), mid)
		}
	}
	cx, cy, r := size.X/2, size.Y/2, gtx.Dp(30)
	rect(image.Rect(cx-r, cy, cx+r, cy+px), faint)
	rect(image.Rect(cx, cy-r, cx+px, cy+r), faint)
	for i := 1; i <= 2; i++ {
		d := i * r / 2
		rect(image.Rect(cx-d, cy-d, cx+d+px, cy-d+px), faint)
		rect(image.Rect(cx-d, cy+d, cx+d+px, cy+d+px), faint)
	}
	h := fnv.New64a()
	h.Write([]byte(creatorKey(name)))
	bits := h.Sum64()
	x, top, height := pad*2, size.Y-pad*2-gtx.Dp(14), gtx.Dp(14)
	for i := 0; i < 24 && x < size.X-pad*2; i++ {
		w := px * (1 + int(bits>>(uint(i)*2)&3))
		rect(image.Rect(x, top, min(x+w, size.X-pad*2), top+height), mid)
		x += w + px*2
	}
}
