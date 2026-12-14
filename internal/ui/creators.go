package ui

import (
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

const viewCreators = "creators"

type creatorProfile struct {
	name       string
	desktop    []desktopcatalog.Entry
	components []desktopcatalog.Entry
	apps       []model.Application
}

type submissionCredit struct {
	Login       string
	Repo        string
	PR          int
	SubmittedBy string
	Accepted    string // the day, as 2026-12-06
}

//go:embed submissions.json
var submissionJSON []byte

var submissionCredits = func() map[string]submissionCredit {
	var credits map[string]submissionCredit
	if err := json.Unmarshal(submissionJSON, &credits); err != nil {
		panic(err)
	}
	return credits
}()

//go:embed assets/creators/*.png
var creatorAvatarFiles embed.FS

var creatorAvatars = func() map[string]paint.ImageOp {
	avatars := make(map[string]paint.ImageOp)
	files, _ := creatorAvatarFiles.ReadDir("assets/creators")
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".png") {
			continue
		}
		f, err := creatorAvatarFiles.Open("assets/creators/" + file.Name())
		if err != nil {
			continue
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err == nil {
			avatars[creatorKey(strings.TrimSuffix(file.Name(), ".png"))] = paint.NewImageOp(img)
		}
	}
	return avatars
}()

func (a *App) creatorAvatar(gtx layout.Context, name string, side unit.Dp) layout.Dimensions {
	size := min(gtx.Dp(side), min(gtx.Constraints.Max.X, gtx.Constraints.Max.Y))
	if size <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	corner, plate := float32(min(side/8, 8)), colors.surface2
	if !engraved() {
		spec := sharedTheme.Spec()
		corner, plate = spec.Corner.Tile, sharedTheme.Paint(spec.Paint.NavOn, colors.surface)
	}
	return surface(gtx, plate, withAlpha(colors.line, 120), corner, func(gtx layout.Context) layout.Dimensions {
		if avatar, ok := creatorAvatars[creatorKey(name)]; ok {
			return widget.Image{Src: avatar, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		}
		if !engraved() {
			return layout.Center.Layout(gtx, heading(a.theme, unit.Sp(choose(side > 100, 34, 18)), initials(name), sharedTheme.R.Paint(sharedTheme.Spec().Paint.NavOnInk)).Layout)
		}
		creatorMicrographics(gtx, gtx.Constraints.Max, name, colors.subtle)
		return layout.Center.Layout(gtx, monoMediumLabel(a.theme, 14, initials(name), colors.accent).Layout)
	})
}

// items are whole submissions: the parts of a desktop are not counted again.
func (p creatorProfile) items() int { return len(p.desktop) + len(p.apps) }

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func creatorKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func submissionFor(id string) (submissionCredit, bool) {
	if strings.HasPrefix(id, "desktop:") || strings.HasPrefix(id, "fastfetch:") {
		parts := strings.SplitN(id, ":", 3)
		id = strings.Join(parts[:2], ":")
	}
	credit, ok := submissionCredits[id]
	return credit, ok
}

func creatorCategoryVisible(category string) bool {
	switch category {
	case "colorscheme", "launcher", "desktopWidgets", "dock", "notification", "preset", "lockscreen", "wallpaperPicker", "sidebar", "osd", "clipboard", "overview":
		return false
	default:
		return true
	}
}

func creatorDirectory(entries []desktopcatalog.Entry, apps []model.Application) []creatorProfile {
	profiles := map[string]*creatorProfile{}
	get := func(name string) *creatorProfile {
		key := creatorKey(name)
		if profiles[key] == nil {
			profiles[key] = &creatorProfile{name: name}
		}
		return profiles[key]
	}
	for _, e := range entries {
		if !creatorCategoryVisible(e.Category) {
			continue
		}
		if credit, ok := submissionFor(e.CreditID()); ok {
			p := get(credit.Login)
			if e.Part != "" {
				p.components = append(p.components, e)
			} else {
				p.desktop = append(p.desktop, e)
			}
		}
	}
	for _, app := range apps {
		if credit, ok := submissionFor(app.ID); ok {
			p := get(credit.Login)
			p.apps = append(p.apps, app)
		}
	}
	out := make([]creatorProfile, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		an, bn := len(a.desktop)+len(a.apps), len(b.desktop)+len(b.apps)
		if an != bn {
			return an > bn
		}
		return creatorKey(a.name) < creatorKey(b.name)
	})
	return out
}

func (a *App) creatorProfiles() []creatorProfile {
	var entries []desktopcatalog.Entry
	var apps []model.Application
	if a.sourceChoices().Customisations {
		entries = a.desktopEntries
	}
	if a.catalog != nil {
		apps = a.officialShowcaseApps()
	}
	return creatorDirectory(entries, apps)
}

func (a *App) openCreator(name string) {
	a.navigate(viewCreators)
	a.creatorSelected = creatorKey(name)
	a.creatorName = name
	a.creatorFilter, a.creatorShown = "", creatorPageSize
	a.followPage()
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) creatorLink(gtx layout.Context, id, name string, ink color.NRGBA) layout.Dimensions {
	click := a.desktopClickable("creator-link:" + id + ":" + creatorKey(name))
	if click.Clicked(gtx) {
		a.openCreator(name)
		gtx.Execute(op.InvalidateCmd{})
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp("View submissions by " + name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		fg := ink
		if lit(gtx, click) {
			fg = colors.accent
		}
		l := monoLabel(a.theme, 12, name, fg)
		l.MaxLines = 1
		d := l.Layout(gtx)
		if d.Size.X > 0 && d.Size.Y > 1 {
			paint.FillShape(gtx.Ops, withAlpha(fg, 180), clip.Rect(image.Rect(0, d.Size.Y-1, d.Size.X, d.Size.Y)).Op())
		}
		return d
	})
}

func (a *App) heroAttribution(gtx layout.Context, id, author, version string, ink color.NRGBA) layout.Dimensions {
	credit, ok := submissionFor(id)
	if !ok {
		text := author
		if strings.HasPrefix(id, "desktop:") || strings.HasPrefix(id, "fastfetch:") || strings.HasPrefix(id, "ryoku:") {
			text = "Imported catalogue"
		}
		if version != "" {
			if text != "" {
				text += "  ·  "
			}
			text += version
		}
		l := monoLabel(a.theme, 12, text, ink)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	if version != "" {
		version = "  ·  " + version
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.creatorLink(gtx, id, credit.Login, ink)
		}),
		layout.Rigid(monoLabel(a.theme, 12, version, ink).Layout),
	)
}

// featuredCreator takes turns among those with three desktop items or more, one
// week each from Monday in UTC, so everyone sees the same one.
func featuredCreator(profiles []creatorProfile, now time.Time) (creatorProfile, bool) {
	var eligible []creatorProfile
	for _, p := range profiles {
		if len(p.desktop) >= highlightShown {
			eligible = append(eligible, p)
		}
	}
	if len(eligible) == 0 {
		return creatorProfile{}, false
	}
	slices.SortFunc(eligible, func(x, y creatorProfile) int { return strings.Compare(creatorKey(x.name), creatorKey(y.name)) })
	monday := time.Date(1970, 1, 5, 0, 0, 0, 0, time.UTC)
	week := int(now.Sub(monday) / (7 * 24 * time.Hour))
	return eligible[((week%len(eligible))+len(eligible))%len(eligible)], true
}

// highlightShown is how many items the week's creator shows.
const highlightShown = 3

func highlighted(p creatorProfile) []desktopcatalog.Entry {
	items := arrange(p.desktop, "", orderNewest)
	return items[:min(highlightShown, len(items))]
}

const makeGuide = "https://ryoku.dev/develop"

func (a *App) creatorSections(now time.Time) []discoverSection {
	profiles := a.creatorProfiles()
	var out []discoverSection
	var shown []desktopcatalog.Entry
	if p, ok := featuredCreator(profiles, now); ok {
		shown = highlighted(p)
		out = append(out, discoverSection{id: "highlight", build: func(gtx layout.Context) layout.Dimensions { return a.creatorHighlight(gtx, p) }})
	}
	if len(profiles) > 0 {
		out = append(out, discoverSection{id: "everyone", title: "Everyone", build: func(gtx layout.Context) layout.Dimensions {
			return cellGrid(gtx, tileColumns(gtx), len(profiles), func(gtx layout.Context, i int) layout.Dimensions { return a.creatorLine(gtx, profiles[i]) })
		}})
	}
	if fresh := a.newest(shown); len(fresh) > 0 {
		out = append(out, discoverSection{id: "new", title: "New from creators", build: a.cards(fresh)})
	}
	return append(out, discoverSection{id: "make", build: a.makeStrip})
}

func (a *App) creatorPage(gtx layout.Context) layout.Dimensions {
	a.creatorList.Axis = layout.Vertical
	var rows []layout.Widget
	if a.creatorSelected != "" {
		rows = a.creatorDetail(gtx, a.creatorProfiles())
	} else {
		items, profiles := 0, a.creatorProfiles()
		for _, p := range profiles {
			items += p.items()
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return a.pageHead(gtx, pageFacts{count: plural(len(profiles), "creator") + "  ·  " + plural(items, "item")})
		})
		sections := a.creatorSections(time.Now())
		for i, s := range sections {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.section(gtx, s, i+1, len(sections)) })
			})
		}
	}
	return a.scrollList(gtx, &a.creatorList, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return rows[i](gtx)
	})
}

// panel is a card that holds other things.
func panel(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return mediaSurface(gtx, colors.surface, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return content(gtx)
		})
	})
}

func (a *App) creatorHighlight(gtx layout.Context, p creatorProfile) layout.Dimensions {
	open := a.desktopPlaque("creator-highlight")
	if open.Clicked(gtx) {
		a.openCreator(p.name)
		gtx.Execute(op.InvalidateCmd{})
	}
	return panel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 64) }),
					layout.Rigid(layout.Spacer{Width: 14}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(heading(a.theme, 22, p.name, colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 3}.Layout),
							layout.Rigid(label(a.theme, 13, "This week's creator. "+a.craft(p), colors.subtle).Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Rigid(button(a.theme, open, "Open page", false).Layout),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(a.cards(highlighted(p))),
		)
	})
}

func (a *App) makeStrip(gtx layout.Context) layout.Dimensions {
	start := a.desktopPlaque("creator-make")
	if start.Clicked(gtx) {
		openLink(makeGuide)
	}
	return panel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(heading(a.theme, 16, "Make something for Ryoku", colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 3}.Layout),
					layout.Rigid(label(a.theme, 13, "How to build it, test it and send it in.", colors.subtle).Layout),
				)
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			layout.Rigid(button(a.theme, start, "Start here  ↗", true).Layout),
		)
	})
}
