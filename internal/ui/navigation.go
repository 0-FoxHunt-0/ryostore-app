package ui

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"time"

	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var navigationIcons = func() map[string]*widget.Icon {
	out := map[string]*widget.Icon{}
	for name, data := range map[string][]byte{
		viewDiscover: icons.ActionExplore, viewBrowse: icons.ActionViewModule, viewCreators: icons.SocialPeople,
		"promo-play": icons.AVPlayArrow, "promo-pause": icons.AVPause,
		"shells": icons.HardwareDesktopWindows, "look": icons.ImagePalette, "panels": icons.ActionViewQuilt, "apps": icons.NavigationApps, "library": icons.FileFolder,
		desktopPrefix + "subshells": icons.HardwareDesktopWindows, desktopPrefix + "bar": icons.ActionViewDay, desktopPrefix + "colorscheme": icons.ImagePalette, desktopPrefix + "launcher": icons.NavigationApps, desktopPrefix + "desktopWidgets": icons.ActionDashboard, desktopPrefix + "dock": icons.HardwareDock, "software:apps": icons.ActionExtension, "software:flatpak": icons.FileCloudDownload, viewDownloads: icons.FileFileDownload, viewDevApps: icons.ActionCode,
		desktopPrefix + "fastfetch":       icons.HardwareComputer,
		desktopPrefix + "rice":            icons.ImageStyle,
		desktopPrefix + "all":             icons.ActionViewModule,
		desktopPrefix + "settings":        icons.ActionSettings,
		desktopPrefix + "notification":    icons.SocialNotifications,
		desktopPrefix + "preset":          icons.ActionBookmark,
		desktopPrefix + "lockscreen":      icons.ActionLock,
		desktopPrefix + "wallpaperPicker": icons.ImagePhoto,
		desktopPrefix + "sidebar":         icons.ActionViewColumn,
		desktopPrefix + "osd":             icons.ImageTune,
		desktopPrefix + "powerMenu":       icons.ActionPowerSettingsNew,
		desktopPrefix + "clipboard":       icons.ContentContentPaste,
		desktopPrefix + "recording":       icons.AVFiberManualRecord,
		desktopPrefix + "overview":        icons.ActionViewQuilt,
		desktopPrefix + "polkit":          icons.ActionVerifiedUser,
		desktopPrefix + "cheatsheet":      icons.HardwareKeyboard,
		desktopPrefix + "installed":       icons.ActionExtension,
		viewInstalled:                     icons.FileFolder, viewUpdates: icons.NavigationRefresh, viewPreferences: icons.ActionSettings,
		"search": icons.ActionSearch, "collapse": icons.NavigationChevronLeft, "expand": icons.NavigationChevronRight, "collapse-all": icons.NavigationUnfoldLess,
	} {
		icon, err := widget.NewIcon(data)
		if err == nil {
			out[name] = icon
		}
	}
	return out
}()

// The same icons as Material Symbols Rounded, for the styles that draw those;
// a name_fill drawing is the one a chosen destination wears.
//
//go:embed assets/symbols/*.ivg
var symbolFiles embed.FS

var roundedIcons = func() map[string]*widget.Icon {
	out := map[string]*widget.Icon{}
	files, _ := symbolFiles.ReadDir("assets/symbols")
	for _, file := range files {
		data, _ := symbolFiles.ReadFile("assets/symbols/" + file.Name())
		if icon, err := widget.NewIcon(data); err == nil {
			out[strings.TrimSuffix(file.Name(), ".ivg")] = icon
		}
	}
	return out
}()

var roundedNames = map[string]string{
	viewDiscover: "explore", viewBrowse: "grid_view", viewCreators: "group",
	"shells": "desktop_windows", "look": "palette", "panels": "select_window", "apps": "apps", "library": "inventory_2",
	"software:apps":             "rocket_launch",
	desktopPrefix + "subshells": "desktop_windows", desktopPrefix + "bar": "toolbar", desktopPrefix + "colorscheme": "palette",
	desktopPrefix + "launcher": "apps", desktopPrefix + "desktopWidgets": "widgets", desktopPrefix + "dock": "dock_to_bottom",
	desktopPrefix + "fastfetch": "terminal", desktopPrefix + "rice": "image", desktopPrefix + "all": "grid_view", desktopPrefix + "settings": "settings",
	desktopPrefix + "notification": "notifications", desktopPrefix + "preset": "bookmark", desktopPrefix + "lockscreen": "lock",
	desktopPrefix + "wallpaperPicker": "image", desktopPrefix + "sidebar": "dock_to_left", desktopPrefix + "osd": "volume_up",
	desktopPrefix + "powerMenu": "power_settings_new", desktopPrefix + "clipboard": "content_paste", desktopPrefix + "recording": "videocam",
	desktopPrefix + "overview": "select_window", desktopPrefix + "polkit": "verified_user", desktopPrefix + "cheatsheet": "keyboard",
	desktopPrefix + "installed": "deployed_code",
	viewInstalled:               "inventory_2", viewUpdates: "refresh", viewPreferences: "settings",
	"search": "search", "collapse": "chevron_left", "expand": "chevron_right", "collapse-all": "unfold_less",
}

// iconFor is the style's drawing of one of the icons above.
func iconFor(id string, chosen bool) *widget.Icon {
	if sharedTheme.Spec().Look.Icons == "Material Symbols Rounded" {
		name := roundedNames[id]
		if icon := roundedIcons[name+"_fill"]; chosen && icon != nil {
			return icon
		}
		if icon := roundedIcons[name]; icon != nil {
			return icon
		}
	}
	return navigationIcons[id]
}

//go:embed assets/nix-snowflake.png
var nixSnowflakeData []byte

//go:embed assets/flatpak-mark.png
var flatpakMarkData []byte

func decodeMark(data []byte) image.Image {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return img
}

var brandedMarks = map[string]image.Image{
	"software:nix":     decodeMark(nixSnowflakeData),
	"software:flatpak": decodeMark(flatpakMarkData),
}

type markKey struct {
	id  string
	ink color.NRGBA
}

var markCache = map[markKey]paint.ImageOp{}

func navIcon(gtx layout.Context, id string, ink color.NRGBA) layout.Dimensions {
	mark, ok := brandedMarks[id]
	if !ok {
		glyph := iconFor(id, false)
		if glyph == nil {
			glyph = iconFor(viewBrowse, false)
		}
		return glyph.Layout(gtx, ink)
	}
	key := markKey{id, ink}
	texture, ok := markCache[key]
	if !ok {
		bounds := mark.Bounds()
		img := image.NewNRGBA(bounds)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				_, _, _, alpha := mark.At(x, y).RGBA()
				c := ink
				c.A = uint8(uint32(ink.A) * alpha / 65535)
				img.SetNRGBA(x, y, c)
			}
		}
		if len(markCache) >= 16 {
			clear(markCache)
		}
		texture = paint.NewImageOp(img)
		markCache[key] = texture
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	return widget.Image{Src: texture, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
}

func (a *App) navigation(gtx layout.Context, compact bool) layout.Dimensions {
	fill(gtx, colors.rail)
	return layout.Inset{Top: unit.Dp(18), Bottom: unit.Dp(14), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.brand(gtx, compact) }),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !a.marketplaceEnabled() {
					return layout.Dimensions{}
				}
				if compact {
					if a.compactSearchBtn.Clicked(gtx) {
						a.focusSearch(gtx)
					}
					return a.railAction(gtx, &a.compactSearchBtn, "search", "Search", true, false)
				}
				return a.searchBox(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return a.marketNavRows(gtx, compact) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					w := gtx.Constraints.Max.X
					h := max(1, gtx.Dp(1))
					paint.FillShape(gtx.Ops, colors.line, clip.Rect(image.Rect(0, 0, w, h)).Op())
					return layout.Dimensions{Size: image.Pt(w, h)}
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.preferencesButton.Clicked(gtx) {
					a.navigate(viewPreferences)
				}
				return a.railAction(gtx, &a.preferencesButton, viewPreferences, "Settings", compact, a.view == viewPreferences)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.collapseButton.Clicked(gtx) {
					a.collapsed = !compact
					a.navigationExpanded = compact
				}
				name, id := "Collapse", "collapse"
				if compact {
					name, id = "Expand", "expand"
				}
				return a.railAction(gtx, &a.collapseButton, id, name, compact, false)
			}),
		)
	})
}

func (a *App) railAction(gtx layout.Context, click *kit.Click, id, name string, compact, selected bool) layout.Dimensions {
	if !engraved() {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(sharedTheme.Spec().Size.NavHeight))))
		return a.navRow(gtx, click, navRowSpec{id: id, title: name, compact: compact, selected: selected})
	}
	fg, bg := colors.subtle, color.NRGBA{}
	if selected {
		fg = colors.accent
		if id == viewPreferences {
			bg = blendColor(colors.rail, colors.accent, 0.12)
		}
	} else if lit(gtx, click) {
		fg = colors.bright
		bg = colors.surface2
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return roundedBackground(gtx, bg, func(gtx layout.Context) layout.Dimensions {
			in := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(10)}
			if compact {
				in = layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				icon := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Dp(unit.Dp(21)), gtx.Dp(unit.Dp(21)))
					gtx.Constraints.Max = gtx.Constraints.Min
					return navIcon(gtx, id, fg)
				}
				if compact {
					return layout.Center.Layout(gtx, icon)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(icon), layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout), layout.Flexed(1, mediumLabel(a.theme, unit.Sp(14), name, fg).Layout))
			})
		})
	})
}

type navRowSpec struct {
	id, title, count  string
	compact, selected bool
	// a leaf is a page in a folder and has no icon
	leaf bool
	// a row that folds carries a chevron, turned from 0 closed to 1 open
	folds, dot bool
	turn       float32
	// marked is a selection the rail already draws, gliding between its rows
	marked bool
}

// navRow is a row of the sidebar in the styles that are not engraved: icon and
// name in the style's own destination, with no guides, numerals or glosses.
func (a *App) navRow(gtx layout.Context, click *kit.Click, row navRowSpec) layout.Dimensions {
	th := sharedTheme
	spec := th.Spec()
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	ink := th.R.Paint(spec.Paint.NavInk)
	if row.selected {
		ink = th.R.Paint(spec.Paint.NavOnInk)
	}
	if a.cardPlanes == nil {
		a.cardPlanes = map[string]*kit.PressPlane{}
	}
	plane := a.cardPlanes["nav:"+row.id]
	if plane == nil {
		plane = new(kit.PressPlane)
		a.cardPlanes["nav:"+row.id] = plane
	}
	center := func(x int, w layout.Widget) int {
		rec := op.Record(gtx.Ops)
		d := w(gtx)
		call := rec.Stop()
		defer op.Offset(image.Pt(x, (size.Y-d.Size.Y)/2)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return d.Size.X
	}
	icon := func(id string, edge float32) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(unit.Dp(edge))
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			if row.selected && brandedMarks[id] == nil {
				return iconFor(id, true).Layout(gtx, ink)
			}
			return navIcon(gtx, id, ink)
		}
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(row.title).Add(gtx.Ops)
		semantic.SelectedOp(row.selected).Add(gtx.Ops)
		if row.selected && !row.marked {
			drawNavMark(gtx, bounds)
		}
		// the layer and ripple take the row's own ink, the indicator's when chosen
		plane.Ink = ink
		plane.Wash(gtx, th, click, bounds, spec.Corner.Nav, false)
		ring := gtx.Dp(unit.Dp(spec.Size.FocusRingGap + spec.Size.FocusRingWidth))
		plane.Ring(gtx, th, click, bounds.Inset(ring), spec.Corner.Nav)

		iconSize, inset := spec.Size.NavIcon, gtx.Dp(unit.Dp(spec.Size.NavInset))
		if row.compact {
			side := gtx.Dp(unit.Dp(iconSize))
			center((size.X-side)/2, icon(row.id, iconSize))
			if row.dot {
				a.treeDot(gtx, image.Pt((size.X+side)/2, (size.Y-side)/2))
			}
			return layout.Dimensions{Size: size}
		}
		x, end := inset, size.X-inset
		role := th.T.Label
		lead := gtx.Dp(unit.Dp(iconSize)) + gtx.Dp(unit.Dp(spec.Size.NavGap))
		switch {
		case row.leaf:
			x += lead
		default:
			center(x, icon(row.id, iconSize))
			x += lead
		}
		if role.Face.Weight > font.Medium {
			role = th.T.Row
		}
		if row.folds {
			side := gtx.Dp(20)
			end -= side
			center(end, func(gtx layout.Context) layout.Dimensions {
				middle := f32.Pt(float32(side)/2, float32(side)/2)
				defer op.Affine(f32.Affine2D{}.Rotate(middle, row.turn*math.Pi/2)).Push(gtx.Ops).Pop()
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				return navIcon(gtx, "expand", ink)
			})
			end -= gtx.Dp(8)
		}
		if row.dot {
			a.treeDot(gtx, image.Pt(end-gtx.Dp(4), size.Y/2))
			end -= gtx.Dp(16)
		}
		if row.count != "" {
			rec := op.Record(gtx.Ops)
			d := navCount(gtx, ink, row.count)
			call := rec.Stop()
			end -= d.Size.X
			off := op.Offset(image.Pt(end, (size.Y-d.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
			end -= gtx.Dp(8)
		}
		center(x, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, end-x), size.Y)}
			return kit.Label{Style: role, Color: ink, MaxLines: 1}.Layout(gtx, th, row.title)
		})
		return layout.Dimensions{Size: size}
	})
}

// navCount takes only its own width: the row keeps the rest for the name.
func navCount(gtx layout.Context, ink color.NRGBA, count string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Text(sharedTheme, sharedTheme.T.Caption, ink, count)(gtx)
}

// drawNavMark is the plate of the chosen destination, with the bar Fluent puts
// at its leading edge.
func drawNavMark(gtx layout.Context, bounds image.Rectangle) {
	th := sharedTheme
	spec := th.Spec()
	kit.FillPart(gtx, th, bounds, spec.Corner.Nav, th.Paint(spec.Paint.NavOn, colors.rail))
	if width := gtx.Dp(unit.Dp(spec.Size.NavBar)); width > 0 {
		middle, half := (bounds.Min.Y+bounds.Max.Y)/2, gtx.Dp(8)
		kit.FillPart(gtx, th, image.Rect(bounds.Min.X, middle-half, bounds.Min.X+width, middle+half), spec.Size.NavBar, colors.accent)
	}
}

// focusSearch opens the sidebar if it is shut and goes to the search field,
// which is there to be focused only once the sidebar is wide enough.
func (a *App) focusSearch(gtx layout.Context) {
	if !a.marketplaceEnabled() {
		return
	}
	a.collapsed, a.navigationExpanded = false, true
	a.searchAsked = true
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) shortcuts(gtx layout.Context) {
	if a.asking.Dialog.Open {
		return
	}
	filters := []event.Filter{key.Filter{Name: "/"}, key.Filter{Name: "1", Required: key.ModCtrl}, key.Filter{Name: "2", Required: key.ModCtrl}, key.Filter{Name: "3", Required: key.ModCtrl}, key.Filter{Name: "4", Required: key.ModCtrl}, key.Filter{Name: "5", Required: key.ModCtrl}, key.Filter{Name: "F", Required: key.ModCtrl}, key.Filter{Name: "F", Required: key.ModCtrl | key.ModShift}, key.Filter{Name: key.NameReturn, Required: key.ModCtrl}, key.Filter{Name: ",", Required: key.ModCtrl}, key.Filter{Name: "\\", Required: key.ModCtrl}, key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt}, key.Filter{Name: key.NameRightArrow, Required: key.ModAlt}}
	if (a.selectedID != "" || a.desktopSelected != "") && !gtx.Focused(&a.query.Editor) {
		// a page with pictures turns them with the bare arrows
		filters = append(filters, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
	}
	if !a.menuOpen {
		// an open menu shuts on Escape before anything else does
		filters = append(filters, key.Filter{Name: key.NameEscape})
	}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		event, ok := e.(key.Event)
		if !ok || event.State != key.Press {
			continue
		}
		if a.view == viewWelcome {
			if a.bootstrapBusy {
				continue
			}
			if event.Name == key.NameReturn {
				a.advanceOnboarding()
			}
			if event.Name == key.NameEscape && a.welcomeStep > 0 {
				a.welcomeStep--
				gtx.Execute(op.InvalidateCmd{})
			}
			continue
		}
		switch event.Name {
		case "1":
			a.navigate(viewDiscover)
		case "2":
			a.navigate(viewCreators)
		case "3":
			a.navigate(desktopPrefix + "subshells")
		case "4":
			for _, f := range a.tree() {
				if f.id == "apps" {
					a.openTreeRow(f.rows[0])
				}
			}
		case "5":
			a.navigate(a.installedPage())
		case "/":
			if !gtx.Focused(&a.query.Editor) {
				a.focusSearch(gtx)
			}
		case key.NameReturn:
			if a.view == viewWelcome {
				a.advanceOnboarding()
			} else if a.searching() {
				a.openBestResult(gtx.Now)
			} else if a.view == viewBrowse {
				a.ensureDiscoverCache()
				if len(a.discoverApps) > 0 {
					a.openDetail(a.discoverApps[0])
				}
			} else if a.view == viewDiscover {
				if items := a.promotions(); len(items) > 0 {
					p := items[a.promoIndex%len(items)]
					if p.desktop != nil {
						a.openDesktopEntry(*p.desktop, gtx.Now)
					} else if p.app != nil {
						a.openDetail(*p.app)
					} else {
						a.navigate(viewBrowse)
					}
				}
			}
		case "F":
			if event.Modifiers.Contain(key.ModShift) && a.softwareEnabled() {
				if a.view != viewBrowse || a.selectedID != "" {
					a.navigate(viewBrowse)
				}
				a.sourcesOpen = !a.sourcesOpen
			} else {
				a.focusSearch(gtx)
			}
		case ",":
			a.navigate(viewPreferences)
		case "\\":
			compact := a.collapsed || a.narrow && !a.navigationExpanded
			a.collapsed = !compact
			a.navigationExpanded = compact
		case key.NameEscape:
			if a.view == viewWelcome {
				a.skipOnboarding()
			}
			if a.narrow && a.navigationExpanded {
				a.navigationExpanded = false
				continue
			}
			a.sourcesOpen = false
			if a.searching() {
				a.query.SetText("")
				gtx.Execute(op.InvalidateCmd{})
			}
			a.desktopSelected, a.selectedID = "", ""
		case key.NameLeftArrow, key.NameRightArrow:
			step := choose(event.Name == key.NameLeftArrow, -1, 1)
			if a.selectedID != "" || a.desktopSelected != "" {
				a.setGalleryIndex(a.galleryIndex+step, a.galleryCount, gtx.Now)
			} else if a.view == viewDiscover {
				a.selectPromo(a.promoIndex+step, len(a.promotions()), gtx.Now)
			}
		}
	}
}

func (a *App) navigationMotion(gtx layout.Context, content layout.Widget) layout.Dimensions {
	if a.motionReduced() || a.motionStart.IsZero() {
		return content(gtx)
	}
	elapsed := gtx.Now.Sub(a.motionStart)
	fade := float32(elapsed) / float32(took(240*time.Millisecond, sharedTheme.Spec().Motion.Effects))
	slide := float32(elapsed) / float32(took(300*time.Millisecond, sharedTheme.Spec().Motion.Spatial))
	if fade >= 1 && slide >= 1 {
		a.motionStart = time.Time{}
		return content(gtx)
	}
	opVal := anim.EaseOutCubic(max(0, min(1, fade)))
	glide := anim.EaseOutCubic(max(0, min(1, slide)))
	if !engraved() {
		glide = ease(max(0, min(1, slide)))
	}
	shift := float32(gtx.Dp(12)) * (1 - glide)
	defer paint.PushOpacity(gtx.Ops, opVal).Pop()
	defer op.Offset(image.Pt(int(shift), 0)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{})
	return content(gtx)
}
