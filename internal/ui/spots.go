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
	"gioui.org/widget"
	"gioui.org/widget/material"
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
	return cellGrid(gtx, min(3, tileColumns(gtx)), len(row), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = spotHeight(gtx, row)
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

// spotHeight is one height for a row of different states: tall enough for a
// picture when there is one, and for a few words when every spot is free.
func spotHeight(gtx layout.Context, row []spots.Spot) int {
	for _, s := range row {
		if s.State == spots.Live || s.State == spots.Booked {
			return max(gtx.Dp(190), min(gtx.Dp(240), gtx.Constraints.Max.X*46/100))
		}
	}
	return gtx.Dp(152)
}

// padded is an inset whose smallest height still counts the inset itself.
func padded(gtx layout.Context, in layout.Inset, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y = max(0, gtx.Constraints.Min.Y-gtx.Dp(in.Top)-gtx.Dp(in.Bottom))
	return in.Layout(gtx, content)
}

// spotWords puts words at the top of a card without a picture, and foot along
// its lower edge.
func spotWords(gtx layout.Context, foot layout.Widget, lines ...layout.Widget) layout.Dimensions {
	return padded(gtx, layout.UniformInset(16), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				children := make([]layout.FlexChild, 0, len(lines))
				for _, line := range lines {
					children = append(children, layout.Rigid(line))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return foot(gtx)
			}),
		)
	})
}

// twoLines is a line over a smaller one.
func twoLines(first, second material.LabelStyle) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		first.MaxLines, second.MaxLines = 1+strings.Count(first.Text, "\n"), 1
		children := []layout.FlexChild{layout.Rigid(first.Layout)}
		if second.Text != "" {
			children = append(children, layout.Rigid(layout.Spacer{Height: 2}.Layout), layout.Rigid(second.Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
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
	price, note := heading(a.theme, 14, "Booking opens soon", ink), label(a.theme, 12, "", soft)
	if board.Booking {
		price.Text, note.Text = fmt.Sprintf("$%d a week\n$%d for 4 weeks", board.Week, board.Month), spotNote(s, board.Launched)
	}
	foot := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Flexed(1, twoLines(price, note))}
		if board.Booking {
			children = append(children, layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(small(a.theme, book, "Book this spot", true)))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
	line := label(a.theme, 13, "A GitHub repository or a website, shown to everyone who opens the store.", soft)
	line.MaxLines = 2
	return surface(gtx, fillInk, edge, corner, func(gtx layout.Context) layout.Dimensions {
		return spotWords(gtx, foot, heading(a.theme, 18, "Put your project here", ink).Layout, layout.Spacer{Height: 4}.Layout, line.Layout)
	})
}

func (a *App) reservedSpot(gtx layout.Context) layout.Dimensions {
	return mediaSurface(gtx, colors.surface, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		bounds := image.Rectangle{Max: gtx.Constraints.Min}
		if engraved() {
			kit.Hatch(gtx.Ops, clip.Rect(bounds).Path(), bounds, gtx.Dp(12), gtx.Dp(1), withAlpha(colors.line, 120))
		}
		return spotWords(gtx, label(a.theme, 13, "Ryoku is checking this project.", colors.subtle).Layout, heading(a.theme, 18, "Reserved", colors.bright).Layout)
	})
}

// takenSpot is a booked or live card. Only a live one leads anywhere.
func (a *App) takenSpot(gtx layout.Context, i int, s spots.Spot, launched bool) layout.Dimensions {
	visit := a.desktopPlaque(fmt.Sprint("spot:", i))
	if visit.Clicked(gtx) && s.State == spots.Live && s.Link != "" {
		openLink(s.Link)
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Min.Y)
	return mediaSurface(gtx, colors.surface, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		a.spotPicture(gtx, size, s)
		a.fadeToCard(gtx, size, 0.36)
		if s.State == spots.Booked {
			in := gtx
			in.Constraints.Min = image.Point{}
			at := op.Offset(image.Pt(gtx.Dp(12), gtx.Dp(12))).Push(gtx.Ops)
			surface(in, colors.bg, colors.line, choose(engraved(), 6, sharedTheme.Spec().Corner.Button), func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4, Left: 10, Right: 10}.Layout(gtx, heading(a.theme, 13, "Booked", colors.bright).Layout)
			})
			at.Pop()
		}
		in := gtx
		in.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: size}
		record := op.Record(gtx.Ops)
		words := layout.Inset{Bottom: 14, Left: 16, Right: 14}.Layout(in, func(gtx layout.Context) layout.Dimensions {
			name, line, note := heading(a.theme, 17, s.Name, colors.bright), label(a.theme, 13, s.Line, colors.bright), label(a.theme, 12, spotNote(s, launched), colors.subtle)
			name.MaxLines, line.MaxLines, note.MaxLines = 1, 2, 1
			children := []layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(name.Layout), layout.Rigid(layout.Spacer{Height: 3}.Layout),
					layout.Rigid(line.Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(note.Layout))
			})}
			if s.State == spots.Live && s.Link != "" {
				text := choose(note.Text == "github.com", "GitHub", "Visit")
				children = append(children, layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(small(a.theme, visit, text, false)))
			}
			return layout.Flex{Alignment: layout.End}.Layout(gtx, children...)
		})
		call := record.Stop()
		defer op.Offset(image.Pt(0, size.Y-words.Size.Y)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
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
