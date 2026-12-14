package ui

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/spots"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// loadSpots starts from the saved copy and asks again at most once an hour.
func (a *App) loadSpots(now time.Time) {
	if a.win == nil || now.Sub(a.spotsAsked) < spots.Every {
		return
	}
	first := a.spotsAsked.IsZero()
	a.spotsAsked = now
	if first {
		board, fresh := spots.Saved()
		a.setSpots(board)
		if fresh {
			return
		}
	}
	go func() {
		if board, err := spots.Fetch(context.Background()); err == nil {
			a.setSpots(board)
			a.win.Invalidate()
		}
	}()
}

func (a *App) setSpots(b spots.Board) {
	a.mu.Lock()
	a.spots = b
	a.mu.Unlock()
}

func (a *App) spotBoard() spots.Board {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.spots
}

// spotNote is the small line at a card's foot: when it starts, or where a live
// one leads.
func spotNote(s spots.Spot, launched bool) string {
	const day = "2 January"
	switch {
	case s.State == spots.Live:
		u, err := url.Parse(s.Link)
		if err != nil {
			return ""
		}
		return strings.TrimPrefix(u.Hostname(), "www.")
	case s.State == spots.Booked && !s.Start.IsZero():
		return "Goes live " + s.Start.UTC().Format(day)
	case s.State == spots.Open && !s.Next.IsZero():
		return "Free from " + s.Next.UTC().Format(day)
	case !launched:
		return "Goes live with Ryoku v2"
	}
	return ""
}

func (a *App) sponsoredRow(gtx layout.Context) layout.Dimensions {
	board := a.spotBoard()
	row := board.At(gtx.Now)
	return cellGrid(gtx, tileColumns(gtx), len(row), func(gtx layout.Context, i int) layout.Dimensions {
		// one height for a row of different states: a picture and its words
		gtx.Constraints.Min.Y = gtx.Constraints.Max.X*9/16 + gtx.Dp(130)
		switch s := row[i]; s.State {
		case spots.Open:
			return a.openSpot(gtx, i, s, board)
		case spots.Reserved:
			return a.reservedSpot(gtx)
		default:
			return a.takenSpot(gtx, i, s, board.Launched)
		}
	})
}

// padded is an inset whose smallest height still counts the inset itself.
func padded(gtx layout.Context, in layout.Inset, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y = max(0, gtx.Constraints.Min.Y-gtx.Dp(in.Top)-gtx.Dp(in.Bottom))
	return in.Layout(gtx, content)
}

// spotWords stacks lines in the middle of a card without a picture.
func spotWords(gtx layout.Context, lines ...layout.Widget) layout.Dimensions {
	return padded(gtx, layout.UniformInset(20), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			children := make([]layout.FlexChild, 0, len(lines))
			for _, line := range lines {
				children = append(children, layout.Rigid(line))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (a *App) openSpot(gtx layout.Context, i int, s spots.Spot, board spots.Board) layout.Dimensions {
	book := a.desktopPlaque(fmt.Sprint("spot:", i))
	if book.Clicked(gtx) {
		openLink(spots.Page)
	}
	fillInk, ink, soft, edge := blendColor(colors.surface, colors.accent, 0.16), colors.bright, colors.bright, withAlpha(colors.accent, 90)
	corner := float32(8)
	if !engraved() {
		spec := sharedTheme.Spec()
		corner, fillInk, ink = spec.Corner.Card, sharedTheme.Paint(spec.Paint.NavOn, colors.bg), sharedTheme.R.Paint(spec.Paint.NavOnInk)
		soft, edge = ink, sharedTheme.Paint(spec.Paint.CardStroke, colors.bg)
	}
	gap := func(h unit.Dp) layout.Widget { return layout.Spacer{Height: h}.Layout }
	lines := []layout.Widget{
		heading(a.theme, 20, "Put your project here", ink).Layout, gap(8),
		label(a.theme, 13, "A GitHub repository or a website, shown to everyone who opens the store.", soft).Layout, gap(12),
	}
	if board.Booking {
		lines = append(lines,
			heading(a.theme, 15, fmt.Sprintf("$%d a week, $%d a month", board.Week, board.Month), ink).Layout, gap(14),
			button(a.theme, book, "Book this spot", true).Layout,
		)
		if note := spotNote(s, board.Launched); note != "" {
			lines = append(lines, gap(10), label(a.theme, 12, note, soft).Layout)
		}
	} else {
		lines = append(lines, heading(a.theme, 15, "Booking opens soon", ink).Layout)
	}
	return surface(gtx, fillInk, edge, corner, func(gtx layout.Context) layout.Dimensions { return spotWords(gtx, lines...) })
}

func (a *App) reservedSpot(gtx layout.Context) layout.Dimensions {
	return mediaSurface(gtx, colors.surface, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		bounds := image.Rectangle{Max: gtx.Constraints.Min}
		if engraved() {
			kit.Hatch(gtx.Ops, clip.Rect(bounds).Path(), bounds, gtx.Dp(12), gtx.Dp(1), withAlpha(colors.line, 120))
		}
		return spotWords(gtx,
			heading(a.theme, 18, "Reserved", colors.bright).Layout,
			layout.Spacer{Height: 6}.Layout,
			label(a.theme, 13, "Ryoku is checking this project.", colors.subtle).Layout,
		)
	})
}

// takenSpot is a booked or live card. Only a live one leads anywhere.
func (a *App) takenSpot(gtx layout.Context, i int, s spots.Spot, launched bool) layout.Dimensions {
	visit := a.desktopPlaque(fmt.Sprint("spot:", i))
	if visit.Clicked(gtx) && s.State == spots.Live && s.Link != "" {
		openLink(s.Link)
	}
	return mediaSurface(gtx, colors.surface, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		height := gtx.Constraints.Min.Y
		art := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.X*9/16)
		a.spotPicture(gtx, art, s)
		if s.State == spots.Booked {
			tag := op.Record(gtx.Ops)
			in := gtx
			in.Constraints.Min = image.Point{}
			dims := surface(in, colors.bg, colors.line, choose(engraved(), 6, sharedTheme.Spec().Corner.Button), func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4, Left: 10, Right: 10}.Layout(gtx, heading(a.theme, 13, "Booked", colors.bright).Layout)
			})
			call := tag.Stop()
			at := op.Offset(image.Pt(gtx.Dp(12), art.Y-dims.Size.Y-gtx.Dp(12))).Push(gtx.Ops)
			call.Add(gtx.Ops)
			at.Pop()
		}
		defer op.Offset(image.Pt(0, art.Y)).Push(gtx.Ops).Pop()
		in := gtx
		in.Constraints.Min.Y = height - art.Y
		words := padded(in, layout.Inset{Top: 12, Bottom: 12, Left: 14, Right: 14}, func(gtx layout.Context) layout.Dimensions {
			name, line, note := heading(a.theme, 16, s.Name, colors.bright), label(a.theme, 13, s.Line, colors.subtle), label(a.theme, 12, spotNote(s, launched), colors.subtle)
			name.MaxLines, line.MaxLines, note.MaxLines = 1, 2, 1
			return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name.Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(line.Layout))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, note.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if s.State != spots.Live || s.Link == "" {
									return layout.Dimensions{}
								}
								text := choose(spotNote(s, launched) == "github.com", "GitHub", "Visit")
								return marketButton{theme: a.theme, plaque: visit, text: text, small: true, Inset: layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}}.Layout(gtx)
							}),
						)
					})
				}),
			)
		})
		return layout.Dimensions{Size: image.Pt(art.X, art.Y+words.Size.Y)}
	})
}

func (a *App) spotPicture(gtx layout.Context, size image.Point, s spots.Spot) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	id := "spot:" + s.Picture
	if s.Picture != "" && a.win != nil {
		a.loadImageAsset(id, "screenshot", 0, []string{s.Picture})
	}
	if art, ok := a.screenshot(id, 0); ok {
		gtx.Constraints = layout.Exact(size)
		widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
		return
	}
	paint.Fill(gtx.Ops, colors.surface2)
}
