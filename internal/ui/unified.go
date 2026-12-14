package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

const desktopPrefix = "desktop:"

func isDesktopView(view string) bool { return strings.HasPrefix(view, desktopPrefix) }

func desktopViewLabel(view string) string {
	key := strings.TrimPrefix(view, desktopPrefix)
	if key == "all" {
		return "Browse customisation"
	}
	if key == "installed" {
		return "Installed components"
	}
	for _, category := range desktopcatalog.Categories {
		if category.ID == key {
			return category.Label
		}
	}
	return "Customisation"
}

func softwareViewLabel(source string) string {
	switch source {
	case "nix-flake":
		return "Ryoku apps"
	case "nix-profile":
		return "Nixpkgs"
	case "flatpak":
		return "Flatpak"
	default:
		return "Browse all"
	}
}

func (a *App) sourceChoices() state.SourceChoices {
	if a.state != nil && a.state.Data.Sources != nil {
		choices := *a.state.Data.Sources
		if !a.state.Data.SourcesExplicit && choices.Nix && a.selected != model.DistroNixOS {
			choices.Apps = true
		}
		return choices
	}
	return state.DefaultSources()
}

func (a *App) loadSetupChoices() {
	choices := a.sourceChoices()
	a.setupCustom.Value = choices.Customisations
	a.setupApps.Value = choices.Apps
	a.setupNix.Value = choices.Nix
	a.setupFlatpak.Value = choices.Flatpak
	a.setupDownload = choices.Apps || choices.Nix || choices.Flatpak
}

func (a *App) finishSetup() {
	next := state.SourceChoices{Customisations: a.setupCustom.Value, Apps: a.setupApps.Value, Nix: a.setupNix.Value, Flatpak: a.setupFlatpak.Value}

	previous := a.state.Data
	a.state.Data.Sources = &next
	a.state.Data.SourcesExplicit = true
	a.state.Data.WelcomeDone = true
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = err.Error(), true
		return
	}
	a.welcome = false
	a.status, a.statusBad = "", false
	a.navigate(viewDiscover)
	a.invalidateDiscoverCache()
	if a.catalog != nil {
		a.refreshCatalogStats()
	}
	if a.win != nil {
		a.startCatalogRefresh()
		a.win.Invalidate()
	}
}

type marketNav struct {
	id, title, source string
	heading           bool
	depth             int
	expanded          bool
}

type navGroupSpec struct {
	head     marketNav
	children []marketNavNode
}

type marketNavNode struct {
	nav      marketNav
	children []marketNav
}

type animatedNavRow struct {
	nav            marketNav
	scale          float32
	expandProgress float32
}

const primaryDesktopCategoryCount = 9

func (a *App) marketNavGroups() []navGroupSpec {
	choices := a.sourceChoices()
	var groups []navGroupSpec
	addGroup := func(id, title string, children []marketNavNode) {
		if len(children) == 0 {
			return
		}
		open := !a.collapsedGroups[id]
		groups = append(groups, navGroupSpec{
			head:     marketNav{id: id, title: title, heading: true, expanded: open},
			children: children,
		})
	}
	if a.softwareEnabled() {
		var children []marketNavNode
		if choices.Apps {
			children = append(children, marketNavNode{nav: marketNav{id: "software:apps", title: "Ryoku apps", source: "nix-flake", depth: 1}})
		}
		children = append(children, marketNavNode{nav: marketNav{id: viewBrowse, title: "Browse all", depth: 1}})
		if choices.Apps && !choices.Customisations {
			children = append(children, marketNavNode{nav: marketNav{id: viewCreators, title: "Filter by creator", depth: 1}})
		}
		if choices.Nix {
			children = append(children, marketNavNode{nav: marketNav{id: "software:nix", title: "Nixpkgs", source: "nix-profile", depth: 1}})
		}
		if choices.Flatpak {
			children = append(children, marketNavNode{nav: marketNav{id: "software:flatpak", title: "Flatpak", source: "flatpak", depth: 1}})
		}
		addGroup("group:software", "Software", children)
	}
	if choices.Customisations {
		children := []marketNavNode{{nav: marketNav{id: desktopPrefix + "all", title: "Browse all", depth: 1}}, {nav: marketNav{id: viewCreators, title: "Filter by creator", depth: 1}}}
		for _, c := range desktopcatalog.Categories[:primaryDesktopCategoryCount] {
			children = append(children, marketNavNode{nav: marketNav{id: desktopPrefix + c.ID, title: c.Label, depth: 1}})
		}
		var moreChildren []marketNav
		for _, c := range desktopcatalog.Categories[primaryDesktopCategoryCount:] {
			moreChildren = append(moreChildren, marketNav{id: desktopPrefix + c.ID, title: c.Label, depth: 2})
		}
		children = append(children, marketNavNode{
			nav:      marketNav{id: "more-components", title: "More components", heading: true, depth: 1, expanded: a.moreDesktopCategories},
			children: moreChildren,
		})
		addGroup("group:custom", "Customisation", children)
	}
	var library []marketNavNode
	if a.softwareEnabled() {
		library = append(library,
			marketNavNode{nav: marketNav{id: viewInstalled, title: "Installed apps", depth: 1}},
			marketNavNode{nav: marketNav{id: viewUpdates, title: "Updates", depth: 1}},
		)
	}
	if choices.Customisations {
		library = append(library, marketNavNode{nav: marketNav{id: "desktop:installed", title: "Installed desktop", depth: 1}})
	}
	addGroup("group:library", "Library", library)
	return groups
}

func (a *App) marketNavigation() []marketNav {
	var rows []marketNav
	if a.marketplaceEnabled() {
		rows = append(rows, marketNav{id: viewDiscover, title: "Discover"})
	}
	for _, g := range a.marketNavGroups() {
		rows = append(rows, g.head)
		if !g.head.expanded {
			continue
		}
		for _, child := range g.children {
			rows = append(rows, child.nav)
			if child.nav.heading && child.nav.expanded {
				rows = append(rows, child.children...)
			}
		}
	}
	return rows
}

func (a *App) navGroupProgress(gtx layout.Context, id string, open bool) float32 {
	if a.navGroupMotion == nil {
		a.navGroupMotion = map[string]*anim.Tween{}
	}
	tween := a.navGroupMotion[id]
	if tween == nil {
		tween = &anim.Tween{
			Ease: ease,
		}
		a.navGroupMotion[id] = tween
	}
	tween.Duration = took(220*time.Millisecond, sharedTheme.Motion.Unfold)
	target := float32(0)
	if open {
		target = 1
	}
	tween.Set(gtx, target)
	if a.motionReduced() {
		return target
	}
	return tween.Value(gtx)
}

func (a *App) animatedMarketNavigation(gtx layout.Context) []animatedNavRow {
	var rows []animatedNavRow
	if a.marketplaceEnabled() {
		rows = append(rows, animatedNavRow{nav: marketNav{id: viewDiscover, title: "Discover"}, scale: 1})
	}
	for _, g := range a.marketNavGroups() {
		groupScale := a.navGroupProgress(gtx, g.head.id, g.head.expanded)
		rows = append(rows, animatedNavRow{nav: g.head, scale: 1, expandProgress: groupScale})
		if groupScale <= 0.001 {
			continue
		}
		for _, child := range g.children {
			if !child.nav.heading {
				rows = append(rows, animatedNavRow{nav: child.nav, scale: groupScale})
				continue
			}
			childProgress := a.navGroupProgress(gtx, child.nav.id, child.nav.expanded)
			rows = append(rows, animatedNavRow{nav: child.nav, scale: groupScale, expandProgress: childProgress})
			nestedScale := groupScale * childProgress
			if nestedScale <= 0.001 {
				continue
			}
			for _, leaf := range child.children {
				rows = append(rows, animatedNavRow{nav: leaf, scale: nestedScale})
			}
		}
	}
	return rows
}

func (a *App) navSelected(entry marketNav) bool {
	if entry.heading {
		return false
	}
	if entry.source != "" {
		return a.view == viewBrowse && a.source == entry.source
	}
	if entry.id == viewBrowse {
		return a.view == viewBrowse && a.source == sourceAll
	}
	return a.view == entry.id
}

func (a *App) toggleNavGroup(id string) {
	if id == "more-components" {
		a.moreDesktopCategories = !a.moreDesktopCategories
		return
	}
	if a.collapsedGroups == nil {
		a.collapsedGroups = map[string]bool{}
	}
	a.collapsedGroups[id] = !a.collapsedGroups[id]
}

func (a *App) marketNavRows(gtx layout.Context, compact bool) layout.Dimensions {
	a.syncMotion()
	rawRows := a.animatedMarketNavigation(gtx)
	baseRowHeight := func(row marketNav) int {
		if !engraved() {
			return gtx.Dp(unit.Dp(sharedTheme.Spec().Size.NavHeight))
		}
		if compact {
			return gtx.Dp(44)
		}
		if row.heading && row.depth == 0 {
			return gtx.Dp(48)
		}
		return gtx.Dp(40)
	}
	type visibleNavRow struct {
		animatedNavRow
		baseHeight int
		height     int
		bottomGap  int
	}
	rows := make([]visibleNavRow, 0, len(rawRows))
	for _, r := range rawRows {
		bh := baseRowHeight(r.nav)
		gap := gtx.Dp(2)
		h, g := bh, gap
		if r.scale < 0.999 {
			h = int(math.Round(float64(bh) * float64(r.scale)))
			g = int(math.Round(float64(gap) * float64(r.scale)))
		}
		if h <= 0 {
			continue
		}
		rows = append(rows, visibleNavRow{
			animatedNavRow: r,
			baseHeight:     bh,
			height:         h,
			bottomGap:      g,
		})
	}
	offsets := make([]int, len(rows)+1)
	for i, row := range rows {
		offsets[i+1] = offsets[i] + row.height
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		for i, row := range rows {
			if !a.navSelected(row.nav) {
				continue
			}
			first := min(max(a.navigationList.Position.First, 0), len(rows))
			scroll := offsets[first] + a.navigationList.Position.Offset
			a.navSelection.draw(gtx, float32(offsets[i]), float32(offsets[i+1]-row.bottomGap), scroll, a.motionReduced())
			break
		}
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return a.scrollList(gtx, &a.navigationList, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
			entry := rows[index]
			if a.navButtons == nil {
				a.navButtons = map[string]*kit.Click{}
			}
			click := a.navButtons[entry.nav.id]
			if click == nil {
				click = new(kit.Click)
				a.navButtons[entry.nav.id] = click
			}
			if entry.scale >= 0.5 && click.Clicked(gtx) {
				if entry.nav.heading {
					a.toggleNavGroup(entry.nav.id)
				} else if entry.nav.source != "" {
					a.navigate(viewBrowse)
					a.source = entry.nav.source
				} else {
					a.navigate(entry.nav.id)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			continues := index+1 < len(rows) && rows[index+1].nav.depth >= entry.nav.depth
			rowWidth := gtx.Constraints.Max.X
			rowGTX := gtx
			rowGTX.Constraints.Min = image.Pt(rowWidth, entry.baseHeight)
			rowGTX.Constraints.Max = image.Pt(rowWidth, entry.baseHeight)
			if entry.scale < 0.999 {
				defer clip.Rect{Max: image.Pt(rowWidth, entry.height)}.Push(gtx.Ops).Pop()
				defer paint.PushOpacity(gtx.Ops, entry.scale*entry.scale).Pop()
				yOff := -int(float32(entry.baseHeight-entry.height) * 0.25)
				defer op.Offset(image.Pt(0, yOff)).Push(gtx.Ops).Pop()
				layout.Inset{Bottom: 2}.Layout(rowGTX, func(gtx layout.Context) layout.Dimensions {
					return a.treeRow(gtx, click, entry.animatedNavRow, compact, continues)
				})
				return layout.Dimensions{Size: image.Pt(rowWidth, entry.height)}
			}
			return layout.Inset{Bottom: 2}.Layout(rowGTX, func(gtx layout.Context) layout.Dimensions {
				return a.treeRow(gtx, click, entry.animatedNavRow, compact, continues)
			})
		})
	})
}

func treeIconX(depth int) unit.Dp { return unit.Dp(18 + depth*19) }

func (a *App) navRowHoverLean(gtx layout.Context, id string, lit bool) int {
	if a.motionReduced() {
		return 0
	}
	if a.navHoverLean == nil {
		a.navHoverLean = map[string]*anim.Tween{}
	}
	tw := a.navHoverLean[id]
	if tw == nil {
		tw = &anim.Tween{Duration: 180 * time.Millisecond, Ease: ease}
		a.navHoverLean[id] = tw
	}
	target := float32(0)
	if lit {
		target = 1
	}
	tw.Set(gtx, target)
	return int(math.Round(float64(gtx.Dp(2)) * float64(tw.Value(gtx))))
}

func (a *App) navGroupHoldsSelection(groupID string) bool {
	switch groupID {
	case "group:custom":
		return a.view == viewCreators || (isDesktopView(a.view) && a.view != "desktop:installed")
	case "group:software":
		return a.view == viewBrowse || a.selectedID != ""
	case "group:library":
		return a.view == viewInstalled || a.view == viewUpdates || a.view == "desktop:installed"
	case "more-components":
		for _, c := range desktopcatalog.Categories[primaryDesktopCategoryCount:] {
			if a.view == desktopPrefix+c.ID {
				return true
			}
		}
	}
	return false
}

func (a *App) navRowDecoration(row marketNav) (numeral, gloss, trailing string, trailingLit, holds bool) {
	switch row.id {
	case viewDiscover:
		numeral = "00"
	case "group:custom":
		numeral = "02"
		holds = a.navGroupHoldsSelection("group:custom")
		trailing = fmt.Sprintf("%d", len(desktopcatalog.Categories)+2)
	case "group:software":
		numeral = "01"
		holds = a.navGroupHoldsSelection("group:software")
	case "group:library":
		numeral = "03"
		holds = a.navGroupHoldsSelection("group:library")
	case "more-components":
		holds = a.navGroupHoldsSelection("more-components")
		trailing = fmt.Sprintf("%d", len(desktopcatalog.Categories[primaryDesktopCategoryCount:]))
	case viewInstalled:
		if a.visibleInstalledCount(false) > 0 {
			trailing = fmt.Sprintf("%d", a.visibleInstalledCount(false))
		}
	case viewUpdates:
		if a.visibleInstalledCount(true) > 0 {
			trailing = fmt.Sprintf("%d", a.visibleInstalledCount(true))
			trailingLit = true
		}
	case "desktop:installed":
		if len(a.desktopReceipts) > 0 {
			trailing = fmt.Sprintf("%d", len(a.desktopReceipts))
		}
	}
	if desktopLook.Gloss && row.depth == 0 {
		gloss = navGloss(row.id)
	}
	return numeral, gloss, trailing, trailingLit, holds
}

func (a *App) treeRow(gtx layout.Context, click *kit.Click, animRow animatedNavRow, compact, continues bool) layout.Dimensions {
	row := animRow.nav
	selected := a.navSelected(row)
	if !engraved() {
		_, _, count, _, _ := a.navRowDecoration(row)
		if row.heading {
			count = ""
		}
		return a.navRow(gtx, click, navRowSpec{
			id: row.id, title: row.title, count: count, compact: compact, selected: selected,
			heading: row.heading && row.depth == 0, folds: row.heading, turn: animRow.expandProgress, marked: true,
		})
	}
	hovered := lit(gtx, click)
	numeral, gloss, trailing, trailingLit, holds := a.navRowDecoration(row)
	fg := colors.subtle
	if selected {
		fg = colors.accent
	} else if row.heading || hovered {
		fg = colors.bright
	}
	size := gtx.Constraints.Min
	if !compact && row.depth > 0 {
		line := blendColor(colors.rail, colors.subtle, 0.23)
		activeGuide := a.navGroupHoldsSelection("group:custom") || a.navGroupHoldsSelection("group:software") || a.navGroupHoldsSelection("group:library")
		if activeGuide && (selected || row.depth == 1 && a.navGroupHoldsSelection("group:custom") && strings.HasPrefix(row.id, desktopPrefix) ||
			row.depth == 1 && a.navGroupHoldsSelection("group:software") && (row.id == viewBrowse || row.source != "") ||
			row.depth == 1 && a.navGroupHoldsSelection("group:library") && (row.id == viewInstalled || row.id == viewUpdates || row.id == "desktop:installed") ||
			row.depth == 2 && a.navGroupHoldsSelection("more-components")) {
			line = blendColor(colors.rail, colors.accent, 0.45)
		}
		for level := 1; level <= row.depth; level++ {
			x := gtx.Dp(treeIconX(level) - 12)
			bottom := size.Y + gtx.Dp(2)
			if level == row.depth && !continues {
				bottom = size.Y / 2
			}
			paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(x, 0, x+1, bottom)).Op())
			if level == row.depth {
				y := size.Y / 2
				branchColor := line
				if selected {
					branchColor = colors.accent
				}
				paint.FillShape(gtx.Ops, branchColor, clip.Rect(image.Rect(x, y, x+gtx.Dp(8), y+1)).Op())
			}
		}
	}
	lean := 0
	if !compact {
		lean = a.navRowHoverLean(gtx, row.id, hovered && !selected)
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(row.title).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		bg := colors.rail
		if hovered {
			if selected {
				bg = blendColor(colors.rail, colors.accent, 0.12)
			} else {
				bg = colors.surface2
			}
		} else {
			bg.A = 0
		}
		return roundedBackground(gtx, bg, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			glyph := row.id
			if row.heading {
				glyph = "tree-folder"
				if animRow.expandProgress >= 0.5 {
					glyph = "tree-folder-open"
				}
			}
			drawIcon := func(id string, x int, edge unit.Dp, angle float32) {
				side := gtx.Dp(edge)
				y := (size.Y - side) / 2
				off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
				if angle != 0 {
					c := f32.Pt(float32(side)/2, float32(side)/2)
					rot := op.Affine(f32.Affine2D{}.Rotate(c, angle)).Push(gtx.Ops)
					ctx := gtx
					ctx.Constraints = layout.Exact(image.Pt(side, side))
					navIcon(ctx, id, fg)
					rot.Pop()
				} else {
					ctx := gtx
					ctx.Constraints = layout.Exact(image.Pt(side, side))
					navIcon(ctx, id, fg)
				}
				off.Pop()
			}
			if compact {
				drawIcon(glyph, (size.X-gtx.Dp(22))/2, 22, 0)
				return layout.Dimensions{Size: size}
			}
			iconX := gtx.Dp(treeIconX(row.depth)) + lean
			if row.heading {
				angle := animRow.expandProgress * float32(math.Pi/2)
				drawIcon("expand", iconX-gtx.Dp(17), 14, angle)
			}

			labelX := iconX
			if numeral != "" {
				numColor := colors.dim
				if selected || holds || (row.heading && animRow.expandProgress >= 0.5) {
					numColor = colors.accent
				} else if hovered {
					numColor = colors.bright
				}
				numGtx := gtx
				numGtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(26), size.Y)}
				numRec := op.Record(gtx.Ops)
				numDims := monoMediumLabel(a.theme, 11, numeral, numColor).Layout(numGtx)
				numCall := numRec.Stop()
				off := op.Offset(image.Pt(iconX, max(0, (size.Y-numDims.Size.Y)/2))).Push(gtx.Ops)
				numCall.Add(gtx.Ops)
				off.Pop()
				labelX = iconX + numDims.Size.X + gtx.Dp(9)
			} else {
				drawIcon(glyph, iconX, 18, 0)
				labelX = iconX + gtx.Dp(26)
			}

			rightEnd := size.X - gtx.Dp(8)
			if trailing != "" {
				trailColor := colors.dim
				if trailingLit {
					trailColor = colors.accent
				}
				trailGtx := gtx
				trailGtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(40), size.Y)}
				trailRec := op.Record(gtx.Ops)
				trailDims := monoLabel(a.theme, 10, trailing, trailColor).Layout(trailGtx)
				trailCall := trailRec.Stop()
				rightEnd -= trailDims.Size.X
				off := op.Offset(image.Pt(rightEnd, max(0, (size.Y-trailDims.Size.Y)/2))).Push(gtx.Ops)
				trailCall.Add(gtx.Ops)
				off.Pop()
				rightEnd -= gtx.Dp(6)
			}

			if gloss != "" && rightEnd-labelX > gtx.Dp(110) {
				glossGtx := gtx
				glossGtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(40), size.Y)}
				glossRec := op.Record(gtx.Ops)
				glossDims := jpLabel(a.theme, 10, gloss, colors.dim).Layout(glossGtx)
				glossCall := glossRec.Stop()
				rightEnd -= glossDims.Size.X
				off := op.Offset(image.Pt(rightEnd, max(0, (size.Y-glossDims.Size.Y)/2))).Push(gtx.Ops)
				glossCall.Add(gtx.Ops)
				off.Pop()
				rightEnd -= gtx.Dp(6)
			}

			labelGTX := gtx
			labelGTX.Constraints = layout.Constraints{Max: image.Pt(max(0, rightEnd-labelX), size.Y)}
			record := op.Record(gtx.Ops)
			style := mediumLabel(a.theme, 13, row.title, fg)
			style.MaxLines = 1
			d := style.Layout(labelGTX)
			call := record.Stop()
			off := op.Offset(image.Pt(labelX, max(0, (size.Y-d.Size.Y)/2))).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
			return layout.Dimensions{Size: size}
		})
	})
}

func (a *App) desktopPage(gtx layout.Context) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	if a.desktopSelected != "" {
		for _, entry := range a.desktopEntries {
			if entry.ID() == a.desktopSelected {
				return a.desktopDetail(gtx, entry)
			}
		}
		a.desktopSelected = ""
	}
	category := strings.TrimPrefix(a.view, desktopPrefix)
	if category == "all" {
		category = ""
	}
	if a.lastQuery != a.query.Text() {
		a.desktopList.Position = layout.Position{}
		a.lastQuery = a.query.Text()
	}
	entries := desktopcatalog.BrowseFilter(a.desktopEntries, category, a.query.Text())
	if len(entries) == 0 {
		if a.view == desktopPrefix+"rice" && strings.TrimSpace(a.query.Text()) == "" {
			return a.empty(gtx, "No rices yet", "Share yours from Ryogami: open your rice and press Submit to the Store.")
		}
		return a.empty(gtx, "No matches", "Try another name.")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			cols := max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
			return a.scrollList(gtx, &a.desktopList, (len(entries)+cols-1)/cols, func(gtx layout.Context, row int) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				children := make([]layout.FlexChild, 0, cols)
				for col := 0; col < cols; col++ {
					i := row*cols + col
					children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if i >= len(entries) {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
						}
						return layout.Inset{Right: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.staggerReveal(gtx, a.motionStart, i, 0, 16, 280*time.Millisecond, 32*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
								return a.desktopTile(gtx, entries[i])
							})
						})
					}))
				}
				return layout.Flex{}.Layout(gtx, children...)
			})
		}),
	)
}

func (a *App) desktopArtwork(gtx layout.Context, e desktopcatalog.Entry, height unit.Dp, index int) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(height), gtx.Constraints.Max.Y))
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(size)
	urls := e.Artwork()
	id := desktopArtworkID(e)
	if index < len(urls) && a.win != nil {
		a.loadDesktopArtwork(id, index, urls[index], e)
	}
	if a.desktopSelected == e.ID() {
		defer artClip(gtx, size).Push(gtx.Ops).Pop()
	}
	if art, ok := a.screenshot(id, index); ok && len(urls) > index {
		return widget.Image{Src: art, Fit: widget.Fill, Position: layout.Center}.Layout(gtx)
	}
	fill(gtx, colors.surface2)
	return layout.Center.Layout(gtx, heading(a.theme, 15, e.Release.Name, colors.subtle).Layout)
}

func (a *App) openDesktopEntry(e desktopcatalog.Entry, now time.Time) {
	if !a.sourceChoices().Customisations {
		return
	}
	if a.view != viewCreators && (!isDesktopView(a.view) || a.view == "desktop:installed") {
		a.navigate(desktopPrefix + e.Category)
	}
	a.desktopSelected = e.ID()
	a.desktopDetailList.Position = layout.Position{}
	a.galleryIndex = 0
	a.galleryFrom = 0
	a.galleryMotionStart = time.Time{}
	a.desktopMessage = ""
	a.desktopMessageBad = false
	a.detailMotionStart = now
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) desktopTile(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	click := a.desktopClickable(e.ID())
	if click.Clicked(gtx) {
		a.openDesktopEntry(e, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := mediaBorder()
	if lit(gtx, click) {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.hoverLift(gtx, "tile:"+e.ID(), click, func(gtx layout.Context) layout.Dimensions {
			return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
				info := e.Release.Version
				if e.Part != "" {
					info = e.Release.Name + " · " + info
				} else if e.Release.Metadata.ComponentsOnly {
					info += " · Component collection"
				}
				held := ""
				for _, r := range a.desktopReceipts {
					if r.Holds(e) {
						held = r.Label()
						break
					}
				}
				if held != "" && !engraved() {
					// one line for all, so a row of cards keeps one height
					info, held = info+" · "+held, ""
				}
				infoLabel := label(a.theme, 11, info, colors.subtle)
				infoLabel.MaxLines = 1
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.desktopArtwork(gtx, e, unit.Dp(float32(gtx.Constraints.Max.X)/max(gtx.Metric.PxPerDp, 1)*0.5625), 0)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(heading(a.theme, 16, e.Name, colors.bright).Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(infoLabel.Layout))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if held == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 12, Right: 12, Bottom: 12}.Layout(gtx, label(a.theme, 11, held, colors.subtle).Layout)
					}),
				)
			})
		})
	})
}

func (a *App) desktopClickable(key string) *kit.Click {
	if a.desktopButtons == nil {
		a.desktopButtons = map[string]*kit.Click{}
	}
	click := a.desktopButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.desktopButtons[key] = click
	}
	return click
}

func statusBadge(gtx layout.Context, th *material.Theme, text string, fg, bg color.NRGBA) layout.Dimensions {
	corner := float32(6)
	if !engraved() {
		corner = sharedTheme.Spec().Corner.Badge
	}
	return surface(gtx, bg, color.NRGBA{}, corner, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := monoMediumLabel(th, 10, text, fg)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	})
}

// desktopPlaque is desktopClickable for a button.
func (a *App) desktopPlaque(key string) *kit.Plaque {
	if a.desktopPlaques == nil {
		a.desktopPlaques = map[string]*kit.Plaque{}
	}
	plaque := a.desktopPlaques[key]
	if plaque == nil {
		plaque = new(kit.Plaque)
		a.desktopPlaques[key] = plaque
	}
	return plaque
}

func (a *App) desktopEntryInstalled(e desktopcatalog.Entry) bool {
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			return true
		}
	}
	return false
}

func (a *App) desktopStageArtwork(gtx layout.Context, e desktopcatalog.Entry, controls ...layout.Widget) layout.Dimensions {
	urls := e.Artwork()
	id := desktopArtworkID(e)
	author := e.Release.Author
	if author == "" {
		author = ""
	}
	return a.listingHero(gtx, id, e.Name, author, "v"+e.Release.Version, len(urls), func(gtx layout.Context, index int, fit widget.Fit) layout.Dimensions {
		if index >= 0 && index < len(urls) && a.win != nil {
			a.loadDesktopArtwork(id, index, urls[index], e)
		}
		if art, ok := a.screenshot(id, index); ok && index < len(urls) {
			return widget.Image{Src: art, Fit: fit, Position: layout.Center}.Layout(gtx)
		}
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, controls...)
}

func (a *App) desktopDetail(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if a.desktopBack.Clicked(gtx) {
		a.desktopSelected = ""
		a.desktopMessage = ""
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}

	var matchingReceipts []desktopcatalog.Receipt
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			matchingReceipts = append(matchingReceipts, r)
		}
	}

	var relatedParts []desktopcatalog.Entry
	relatedTitle := "Included components"
	if e.Part == "" {
		for _, part := range a.desktopEntries {
			if part.ProductCategory() == e.ProductCategory() && part.Release.ID == e.Release.ID && part.Part != "" {
				relatedParts = append(relatedParts, part)
			}
		}
	} else {
		relatedTitle = "More from " + e.Release.Name
		for _, part := range a.desktopEntries {
			if part.ProductCategory() == e.ProductCategory() && part.Release.ID == e.Release.ID && part.Part != "" && part.ID() != e.ID() {
				relatedParts = append(relatedParts, part)
			}
		}
	}

	var parentCollection *desktopcatalog.Entry
	if e.Part != "" {
		for i := range a.desktopEntries {
			if a.desktopEntries[i].ProductCategory() == e.ProductCategory() && a.desktopEntries[i].Release.ID == e.Release.ID && a.desktopEntries[i].Part == "" {
				parentCollection = &a.desktopEntries[i]
				break
			}
		}
	}

	state := a.desktopAction(e)
	message := state.message

	buildPrimaryRows := func(colGTX layout.Context) []layout.Widget {
		rows := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				back := func(gtx layout.Context) layout.Dimensions {
					return a.heroControl(gtx, &a.desktopBack, "← Back")
				}
				actions := func(gtx layout.Context) layout.Dimensions {
					return a.desktopActionButtons(gtx, e, state)
				}
				return a.desktopStageArtwork(gtx, e, back, actions)
			},
			func(gtx layout.Context) layout.Dimensions {
				status := ""
				if len(matchingReceipts) > 0 {
					status = matchingReceipts[0].Label()
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if status == "" {
									return layout.Dimensions{}
								}
								return monoLabel(a.theme, 12, status, colors.subtle).Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if a.desktopMessage == "" && a.desktopJob == "" {
									return layout.Dimensions{}
								}
								text, ink := a.desktopMessage, colors.ok
								if a.desktopMessageBad {
									ink = colors.bad
								}
								if a.desktopJob != "" {
									text, ink = a.desktopJobText(), colors.accent
								}
								return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.progressNote(gtx, text, ink, a.desktopJob != "")
								})
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if parentCollection == nil {
							return layout.Dimensions{}
						}
						pc := *parentCollection
						btn := a.desktopPlaque("parent:" + pc.ID())
						if btn.Clicked(gtx) {
							a.openDesktopEntry(pc, gtx.Now)
						}
						return marketButton{theme: a.theme, plaque: btn, text: "← " + pc.Name, small: true, Inset: layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}}.Layout(gtx)
					}),
				)
			},
			// Beat 3: YouTube-style Description Box
			func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.detailMotionStart, 2, 0, 14, 280*time.Millisecond, 55*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
					return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if e.Release.Description == "" {
										return layout.Dimensions{}
									}
									return label(a.theme, 13, e.Release.Description, colors.bright).Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if credit, ok := submissionFor(e.CreditID()); e.Release.Author == "" || (ok && strings.EqualFold(e.Release.Author, credit.Login)) {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 8}.Layout(gtx, label(a.theme, 12, "Original authors: "+e.Release.Author, colors.subtle).Layout)
								}),

								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Top: 10}.Layout(gtx, label(a.theme, 12, message, colors.dim).Layout)
								}),
							)
						})
					})
				})
			},
		}

		// Beat 4: Included / Sibling Components
		if len(relatedParts) > 0 {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.detailMotionStart, 3, 0, 14, 280*time.Millisecond, 55*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.ruledSectionHead(gtx, relatedTitle, kit.Pad2(len(relatedParts)))
					})
				})
			})
			cols := 2
			if colGTX.Constraints.Max.X < colGTX.Dp(520) {
				cols = 1
			}
			for start := 0; start < len(relatedParts); start += cols {
				end := min(len(relatedParts), start+cols)
				slice := relatedParts[start:end]
				rowOrder := 3 + start/cols
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return a.staggerReveal(gtx, a.detailMotionStart, rowOrder, 0, 12, 260*time.Millisecond, 45*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, 0, cols)
						for c := 0; c < cols; c++ {
							c := c
							children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if c >= len(slice) {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								right := unit.Dp(10)
								if c == cols-1 {
									right = 0
								}
								return layout.Inset{Right: right}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.includedComponentCard(gtx, slice[c])
								})
							}))
						}
						return layout.Flex{}.Layout(gtx, children...)
					})
				})
			}
		}
		return rows
	}

	rows := buildPrimaryRows(gtx)
	return a.scrollList(gtx, &a.desktopDetailList, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		if i == 0 {
			return layout.Inset{Bottom: 14}.Layout(gtx, rows[i])
		}
		return layout.Inset{Left: 22, Right: 22, Bottom: 14}.Layout(gtx, rows[i])
	})
}

func (a *App) includedComponentCard(gtx layout.Context, part desktopcatalog.Entry) layout.Dimensions {
	click := a.desktopClickable("included:" + part.ID())
	if click.Clicked(gtx) {
		a.openDesktopEntry(part, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	hovered := lit(gtx, click)
	installed := a.desktopEntryInstalled(part)
	bg := withAlpha(colors.surface2, 85)
	border := withAlpha(colors.line, 75)
	chevronColor := colors.dim
	if hovered {
		bg = blendColor(colors.surface, colors.surface2, 0.55)
		border = colors.line
		chevronColor = colors.accent
	}
	iconBg := color.NRGBA{}
	iconFg := colors.bright
	if installed {
		iconBg = color.NRGBA{}
		iconFg = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := func(gtx layout.Context) layout.Dimensions {
			return mediaSurface(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return surface(gtx, iconBg, color.NRGBA{}, 8, func(gtx layout.Context) layout.Dimensions {
								side := gtx.Dp(26)
								gtx.Constraints = layout.Exact(image.Pt(side, side))
								return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									iconSize := gtx.Dp(16)
									gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
									return navIcon(gtx, desktopPrefix+part.Category, iconFg)
								})
							})
						}),
						layout.Rigid(layout.Spacer{Width: 12}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := mediumLabel(a.theme, 14, part.Name, colors.bright)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: 2}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := label(a.theme, 12, desktopViewLabel(desktopPrefix+part.Category), colors.subtle)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !installed {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return monoLabel(a.theme, 10, "Installed", colors.subtle).Layout(gtx)
							})
						}),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							side := gtx.Dp(16)
							gtx.Constraints = layout.Exact(image.Pt(side, side))
							return navIcon(gtx, "expand", chevronColor)
						}),
					)
				})
			})
		}
		if engraved() {
			return row(gtx)
		}
		return a.hoverLift(gtx, "component:"+part.ID(), click, row)
	})
}

func (a *App) softwareVisible(item model.Application) bool {
	choices := a.sourceChoices()
	if item.Ecosystem != nil {
		return choices.Apps
	}
	for _, v := range item.Variants[a.selected] {
		if choices.Nix && (v.Kind == model.ProviderNixProfile || v.Kind == model.ProviderNixConfig) || choices.Flatpak && v.Kind == model.ProviderFlatpak {
			return true
		}
	}
	return false
}

func (a *App) featuredDesktopEntries() []desktopcatalog.Entry {
	var entries []desktopcatalog.Entry
	for _, id := range []string{"glasspane", "tansu", "iris"} {
		for _, e := range a.desktopEntries {
			if e.Category == "subshells" && e.Part == "" && e.Release.ID == id {
				entries = append(entries, e)
				break
			}
		}
	}
	return entries
}

func (a *App) desktopCollectionWithMark(gtx layout.Context, mark string) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	entries := a.featuredDesktopEntries()
	if len(entries) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Featured subshells", mark)
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(entries))
			for _, e := range entries {
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.desktopTile(gtx, e) })
				}))
			}
			return layout.Flex{}.Layout(gtx, children...)
		}),
	)
}

func (a *App) desktopEntryForReceipt(r desktopcatalog.Receipt) (desktopcatalog.Entry, bool) {
	for _, e := range a.desktopEntries {
		if r.Holds(e) && e.Part == "" {
			return e, true
		}
	}
	if r.Category == "barstyles" {
		for _, e := range a.desktopEntries {
			if e.Release.ID == r.ID && e.Part == "bar" {
				return e, true
			}
		}
	}
	return desktopcatalog.Entry{}, false
}

type installedReceiptItem struct {
	receipt     desktopcatalog.Receipt
	name        string
	entry       desktopcatalog.Entry
	hasEntry    bool
	hasUpdate   bool
	baseBucket  string // "subshells", "components", "legacy", "other"
	partLabels  []string
	isFullShell bool
}

func desktopCategoryLabel(kind string) (string, bool) {
	for _, c := range desktopcatalog.Categories {
		if c.ID == kind {
			return c.Label, true
		}
	}
	return "", false
}

func (a *App) classifyReceipt(r desktopcatalog.Receipt) installedReceiptItem {
	name := r.Name
	if name == "" {
		name = r.ID
	}
	entry, hasEntry := a.desktopEntryForReceipt(r)
	hasUpdate := hasEntry && r.Source == "" && storeorigin.Newer(entry.Release.Version, r.Version)

	isFullShell := false
	if r.Category == "subshells" && (!hasEntry || !entry.Release.Metadata.ComponentsOnly) {
		if r.Parts == nil || slices.Contains(r.Parts, "desktop") {
			isFullShell = true
		}
	}

	var partLabels []string
	if !isFullShell && r.Category != "barstyles" {
		seen := map[string]bool{}
		for _, p := range r.Parts {
			kind, _, _ := strings.Cut(p, "/")
			if kind == "" || kind == "core" || kind == "desktop" || seen[kind] {
				continue
			}
			if lbl, ok := desktopCategoryLabel(kind); ok {
				seen[kind] = true
				partLabels = append(partLabels, lbl)
			}
		}
	}

	baseBucket := "components"
	switch {
	case r.Category == "barstyles":
		baseBucket = "legacy"
	case !hasEntry:
		baseBucket = "other"
	case isFullShell:
		baseBucket = "subshells"
	}

	return installedReceiptItem{
		receipt:     r,
		name:        name,
		entry:       entry,
		hasEntry:    hasEntry,
		hasUpdate:   hasUpdate,
		baseBucket:  baseBucket,
		partLabels:  partLabels,
		isFullShell: isFullShell,
	}
}

func (a *App) prepareInstalledReceipts(query string) []installedReceiptItem {
	q := strings.ToLower(strings.TrimSpace(query))
	items := make([]installedReceiptItem, 0, len(a.desktopReceipts))
	for _, r := range a.desktopReceipts {
		item := a.classifyReceipt(r)
		if q != "" {
			haystack := strings.ToLower(item.name + " " + r.ID + " " + r.Source + " " + r.Category + " " + item.entry.Release.Author + " " + strings.Join(item.partLabels, " "))
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		aName := strings.ToLower(items[i].name)
		bName := strings.ToLower(items[j].name)
		if aName != bName {
			if a.installedDesktopReverse {
				return aName > bName
			}
			return aName < bName
		}
		ka := items[i].receipt.ID + ":" + items[i].receipt.Source + ":" + items[i].receipt.Category
		kb := items[j].receipt.ID + ":" + items[j].receipt.Source + ":" + items[j].receipt.Category
		return ka < kb
	})
	return items
}

type installedFilterTab struct {
	id, label string
	count     int
	accent    bool
}

// chipRow is the style's own filter row; it scrolls sideways when it is wider
// than its place.
type chipRow struct {
	kit.Filters
	list layout.List
}

// choiceChips lays out labels as the style's filter chips and calls choose with
// the one that was pressed.
func (a *App) choiceChips(gtx layout.Context, id string, labels []string, counts []int, selected int, choose func(int)) layout.Dimensions {
	if a.chipRows == nil {
		a.chipRows = map[string]*chipRow{}
	}
	row := a.chipRows[id]
	if row == nil {
		row = new(chipRow)
		a.chipRows[id] = row
	}
	row.Labels, row.Counts, row.Selected = labels, counts, selected
	gtx.Constraints.Min = image.Point{}
	dims := row.list.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return row.Filters.Layout(gtx, sharedTheme)
	})
	if chosen, ok := row.Changed(); ok && chosen < len(labels) {
		choose(chosen)
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (a *App) chooseInstalledTab(id string, now time.Time) {
	a.installedDesktopFilter = id
	a.desktopList.Position = layout.Position{}
	a.installedTabMotion = now
}

func (a *App) installedTabStrip(gtx layout.Context, tabs []installedFilterTab) layout.Dimensions {
	if !engraved() {
		labels, counts, selected := make([]string, len(tabs)), make([]int, len(tabs)), 0
		for i, tab := range tabs {
			labels[i], counts[i] = tab.label, tab.count
			if tab.id == a.installedDesktopFilter {
				selected = i
			}
		}
		return a.choiceChips(gtx, "installed", labels, counts, selected, func(i int) { a.chooseInstalledTab(tabs[i].id, gtx.Now) })
	}
	type measuredTab struct {
		call        op.CallOp
		left, width int
		height      int
		hovered     bool
		active      bool
	}
	measured := make([]measuredTab, len(tabs))
	x := 0
	gap := gtx.Dp(6)
	maxH := 0
	activeLeft, activeRight := 0, 0
	foundActive := false

	for i, tab := range tabs {
		click := a.desktopClickable("installed-filter:" + tab.id)
		if click.Clicked(gtx) {
			if a.installedDesktopFilter != tab.id {
				a.chooseInstalledTab(tab.id, gtx.Now)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		active := a.installedDesktopFilter == tab.id
		hovered := lit(gtx, click)
		fg := colors.subtle
		if active || tab.accent {
			fg = colors.accent
		} else if hovered {
			fg = colors.bright
		}
		labelText := fmt.Sprintf("%s (%d)", tab.label, tab.count)

		rec := op.Record(gtx.Ops)
		tabGTX := gtx
		tabGTX.Constraints.Min = image.Point{}
		dims := click.Layout(tabGTX, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 12, labelText, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
		call := rec.Stop()
		measured[i] = measuredTab{
			call:    call,
			left:    x,
			width:   dims.Size.X,
			height:  dims.Size.Y,
			hovered: hovered,
			active:  active,
		}
		if dims.Size.Y > maxH {
			maxH = dims.Size.Y
		}
		if active {
			activeLeft = x
			activeRight = x + dims.Size.X
			foundActive = true
		}
		x += dims.Size.X
		if i < len(tabs)-1 {
			x += gap
		}
	}

	for _, m := range measured {
		bounds := image.Rect(m.left, 0, m.left+m.width, maxH)
		cut := min(gtx.Dp(6), min(bounds.Dx(), bounds.Dy())/2)
		bg := colors.surface
		if m.hovered && !m.active {
			bg = colors.surface2
		}
		kit.Fill(gtx, sharedTheme, bounds, cut, bg)
		kit.Stroke(gtx, sharedTheme, bounds, cut, max(1, gtx.Dp(1)), colors.line)
	}
	if foundActive && maxH > 0 {
		a.installedTabSelection.draw(gtx, float32(activeLeft), float32(activeRight), maxH, a.motionReduced())
	}
	for _, m := range measured {
		off := op.Offset(image.Pt(m.left, max(0, (maxH-m.height)/2))).Push(gtx.Ops)
		m.call.Add(gtx.Ops)
		off.Pop()
	}
	return layout.Dimensions{Size: image.Pt(x, maxH)}
}

// sortChip turns the order of the installed list around.
func (a *App) sortChip(gtx layout.Context, title string) layout.Dimensions {
	plaque := a.desktopPlaque("installed-sort")
	if plaque.Clicked(gtx) {
		a.installedDesktopReverse = !a.installedDesktopReverse
		a.installedTabMotion = gtx.Now
		a.desktopList.Position = layout.Position{}
		gtx.Execute(op.InvalidateCmd{})
	}
	if !engraved() {
		plaque.Label, plaque.Kind, plaque.Small = title, kit.PlaqueQuiet, true
		return plaque.Layout(gtx, sharedTheme)
	}
	click := &plaque.Click
	fg, bg := colors.subtle, colors.surface
	if lit(gtx, click) {
		fg, bg = colors.bright, colors.surface2
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return cutPanel(gtx, bg, colors.line, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 12, title, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
	})
}

func (a *App) desktopInstalled(gtx layout.Context) layout.Dimensions {
	if a.receiptRefresh.Clicked(gtx) {
		a.desktopReceipts, a.receiptProblems = desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	}
	if a.lastQuery != a.query.Text() {
		a.desktopList.Position = layout.Position{}
		a.lastQuery = a.query.Text()
	}
	allItems := a.prepareInstalledReceipts(a.query.Text())
	counts := map[string]int{}
	for _, item := range allItems {
		if item.hasUpdate {
			counts["updates"]++
		}
		counts[item.baseBucket]++
	}
	if a.installedDesktopFilter != "" && counts[a.installedDesktopFilter] == 0 {
		a.installedDesktopFilter = ""
	}

	a.syncMotion()
	tabs := []installedFilterTab{{id: "", label: "All", count: len(allItems)}}
	for _, spec := range []struct {
		id, label string
		accent    bool
	}{
		{"updates", "Updates", true},
		{"subshells", "Subshells", false},
		{"components", "Component collections", false},
		{"legacy", "Legacy bars", false},
		{"other", "Other", false},
	} {
		if counts[spec.id] > 0 {
			tabs = append(tabs, installedFilterTab{id: spec.id, label: spec.label, count: counts[spec.id], accent: spec.accent})
		}
	}

	countLabel := fmt.Sprintf("%d installed collections", len(a.desktopReceipts))
	if len(allItems) != len(a.desktopReceipts) {
		countLabel = fmt.Sprintf("%d of %d installed collections", len(allItems), len(a.desktopReceipts))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, label(a.theme, 12, countLabel, colors.subtle).Layout),
				layout.Rigid(button(a.theme, &a.receiptRefresh, "Refresh", false).Layout))
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(allItems) == 0 {
				return layout.Dimensions{}
			}
			sortLabel := "Sort: A–Z"
			if a.installedDesktopReverse {
				sortLabel = "Sort: Z–A"
			}
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						dims := a.installedTabStrip(gtx, tabs)
						dims.Size.X = gtx.Constraints.Max.X
						return dims
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.sortChip(gtx, sortLabel)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(a.receiptProblems) == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 12}.Layout(gtx, label(a.theme, 12, fmt.Sprintf("%d unreadable receipts. Existing files have not been changed.", len(a.receiptProblems)), colors.bad).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(a.desktopReceipts) == 0 {
				return a.empty(gtx, "No existing component receipts", "Installed components will appear here.")
			}
			if len(allItems) == 0 {
				return a.empty(gtx, "No matches", "Try another name.")
			}
			cols := max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
			var rows []layout.Widget
			appendGrid := func(items []installedReceiptItem) {
				for start := 0; start < len(items); start += cols {
					end := min(len(items), start+cols)
					slice := items[start:end]
					rows = append(rows, func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, 0, cols)
						for col := 0; col < cols; col++ {
							col := col
							children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if col >= len(slice) {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								right := unit.Dp(10)
								if col == cols-1 {
									right = 0
								}
								return layout.Inset{Right: right, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.installedReceiptTile(gtx, slice[col])
								})
							}))
						}
						return layout.Flex{}.Layout(gtx, children...)
					})
				}
			}

			if a.installedDesktopFilter != "" {
				var filtered []installedReceiptItem
				for _, item := range allItems {
					if (a.installedDesktopFilter == "updates" && item.hasUpdate) || item.baseBucket == a.installedDesktopFilter {
						filtered = append(filtered, item)
					}
				}
				appendGrid(filtered)
			} else {
				grouped := map[string][]installedReceiptItem{}
				for _, item := range allItems {
					key := item.baseBucket
					if item.hasUpdate {
						key = "updates"
					}
					grouped[key] = append(grouped[key], item)
				}
				sections := []struct {
					key, title string
				}{
					{"updates", "Updates available"},
					{"subshells", "Subshells"},
					{"components", "Component collections"},
					{"legacy", "Legacy bars"},
					{"other", "Other installed"},
				}
				var visibleSections []struct {
					title string
					items []installedReceiptItem
				}
				for _, sec := range sections {
					if items := grouped[sec.key]; len(items) > 0 {
						visibleSections = append(visibleSections, struct {
							title string
							items []installedReceiptItem
						}{sec.title, items})
					}
				}
				for secIdx, sec := range visibleSections {
					topPad := unit.Dp(12)
					if secIdx == 0 && engraved() {
						topPad = 0
					}
					title := sec.title
					mark := fmt.Sprintf("%s · %d", kit.Ordinal(secIdx+1, len(visibleSections)), len(sec.items))
					rows = append(rows, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: topPad, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.ruledSectionHead(gtx, title, mark)
						})
					})
					appendGrid(sec.items)
				}
			}
			listStart := a.motionStart
			if a.installedTabMotion.After(listStart) {
				listStart = a.installedTabMotion
			}
			return a.scrollList(gtx, &a.desktopList, len(rows), func(gtx layout.Context, row int) layout.Dimensions {
				return a.staggerReveal(gtx, listStart, row, 0, 14, 260*time.Millisecond, 28*time.Millisecond, rows[row])
			})
		}),
	)
}

func (a *App) installedReceiptTile(gtx layout.Context, item installedReceiptItem) layout.Dimensions {
	r := item.receipt
	name := item.name
	entry, hasEntry := item.entry, item.hasEntry

	var metaParts []string
	if hasEntry && entry.Release.Author != "" {
		metaParts = append(metaParts, entry.Release.Author)
	}
	switch {
	case r.Category == "barstyles":
		metaParts = append(metaParts, "Legacy bar")
	case item.isFullShell:
		metaParts = append(metaParts, "Full subshell")
	case len(item.partLabels) > 0 && len(item.partLabels) <= 2:
		metaParts = append(metaParts, strings.Join(item.partLabels, ", "))
	case len(item.partLabels) > 2:
		metaParts = append(metaParts, fmt.Sprintf("%d components (%s, +%d)", len(r.Parts), item.partLabels[0], len(item.partLabels)-1))
	case len(r.Parts) == 1:
		metaParts = append(metaParts, "1 component")
	case len(r.Parts) > 1:
		metaParts = append(metaParts, fmt.Sprintf("%d components", len(r.Parts)))
	}
	meta := strings.Join(metaParts, " · ")

	var click *kit.Click
	hovered := false
	if hasEntry {
		click = a.desktopClickable("receipt:" + r.Category + ":" + r.Source + ":" + r.ID)
		if click.Clicked(gtx) {
			a.openDesktopEntry(entry, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
		hovered = lit(gtx, click)
	}
	bg := colors.surface
	border := mediaBorder()
	chevronColor := colors.dim
	if hovered {
		bg = blendColor(colors.surface, colors.surface2, 0.35)
		border = colors.accent
		chevronColor = colors.accent
	}

	card := func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					artH := unit.Dp(float32(gtx.Constraints.Max.X) / max(gtx.Metric.PxPerDp, 1) * 0.5625)
					if hasEntry {
						return a.desktopArtwork(gtx, entry, artH, 0)
					}
					size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(artH))
					if size.X <= 0 || size.Y <= 0 {
						return layout.Dimensions{}
					}
					gtx.Constraints = layout.Exact(size)
					fill(gtx, colors.surface2)
					return layout.Center.Layout(gtx, heading(a.theme, 15, name, colors.subtle).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										l := heading(a.theme, 16, name, colors.bright)
										l.MaxLines = 1
										return l.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !hasEntry {
											return layout.Dimensions{}
										}
										side := gtx.Dp(15)
										gtx.Constraints = layout.Exact(image.Pt(side, side))
										return navIcon(gtx, "expand", chevronColor)
									}),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if meta == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									l := label(a.theme, 12, meta, colors.subtle)
									l.MaxLines = 1
									return l.Layout(gtx)
								})
							}),
							layout.Rigid(layout.Spacer{Height: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								badges := []layout.FlexChild{
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return statusBadge(gtx, a.theme, "Installed "+r.Version, colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
									}),
								}
								if item.hasUpdate {
									badges = append(badges,
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, "Update "+entry.Release.Version, colors.accent, blendColor(colors.surface2, colors.accent, 0.16))
										}),
									)
								} else if r.Source != "" {
									badges = append(badges,
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, r.Source, colors.subtle, colors.surface2)
										}),
									)
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx, badges...)
							}),
						)
					})
				}),
			)
		})
	}
	if click != nil {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.hoverLift(gtx, "receipt:"+r.Category+":"+r.Source+":"+r.ID, click, card)
		})
	}
	return card(gtx)
}

func (a *App) componentDiscoveryWithMark(gtx layout.Context, mark string) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	categories := make([]desktopcatalog.Category, 0, 6)
	for _, c := range desktopcatalog.Categories {
		switch c.ID {
		case "bar", "colorscheme", "launcher", "desktopWidgets", "dock", "lockscreen":
			categories = append(categories, c)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Popular categories", mark)
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cols := min(len(categories), max(2, gtx.Constraints.Max.X/gtx.Dp(132)))
			rows := []layout.FlexChild{}
			for row := 0; row < (len(categories)+cols-1)/cols; row++ {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					children := []layout.FlexChild{}
					for col := 0; col < cols; col++ {
						i := row*cols + col
						children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if i >= len(categories) {
								return layout.Dimensions{}
							}
							c := categories[i]
							id := desktopPrefix + c.ID
							if a.desktopButtons == nil {
								a.desktopButtons = map[string]*kit.Click{}
							}
							click := a.desktopButtons["category:"+id]
							if click == nil {
								click = new(kit.Click)
								a.desktopButtons["category:"+id] = click
							}
							if click.Clicked(gtx) {
								a.navigate(id)
							}
							return layout.Inset{Right: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.hoverLift(gtx, "category:"+id, click, func(gtx layout.Context) layout.Dimensions {
										return boxed(gtx, colors.surface2, colors.line, 14, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(27), gtx.Dp(27)))
													return iconFor(id, false).Layout(gtx, colors.accent)
												}),
												layout.Rigid(layout.Spacer{Height: 10}.Layout),
												layout.Rigid(label(a.theme, 13, c.Label, colors.bright).Layout))
										})
									})
								})
							})
						}))
					}
					return layout.Flex{}.Layout(gtx, children...)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
	)
}
