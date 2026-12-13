package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

type sheetPageMeta struct {
	number        string
	where         string
	gloss         string
	categoryGloss string
	code          string
	ordinalAt     int
	ordinalOf     int
}

type sheetSpecFact struct {
	label string
	value string
	lit   bool
}

func desktopCategoryGloss(id string) string {
	switch id {
	case "subshells":
		return "殻"
	case "bar":
		return "帯"
	case "colorscheme":
		return "配色"
	case "launcher":
		return "起動"
	case "desktopWidgets":
		return "部品"
	case "dock":
		return "桟橋"
	case "settings":
		return "設定"
	case "notification":
		return "通知"
	case "preset":
		return "雛形"
	case "lockscreen":
		return "鍵"
	case "wallpaperPicker":
		return "壁紙"
	case "sidebar":
		return "脇"
	case "osd":
		return "表示"
	case "powerMenu":
		return "電源"
	case "clipboard":
		return "貼"
	case "recording":
		return "録画"
	case "overview":
		return "俯瞰"
	case "polkit":
		return "認証"
	case "cheatsheet":
		return "早見"
	case "installed":
		return "構成"
	default:
		return "装飾"
	}
}

func navGloss(id string) string {
	switch id {
	case viewDiscover:
		return "発見"
	case "group:custom":
		return "装飾"
	case "group:software":
		return "導入"
	case "group:library":
		return "蔵書"
	case viewInstalled:
		return "済"
	case viewUpdates:
		return "更新"
	case "desktop:installed":
		return "構成"
	case viewPreferences:
		return "設定"
	default:
		return ""
	}
}

func (a *App) currentSheetMeta() sheetPageMeta {
	meta := sheetPageMeta{
		number:        "00",
		where:         "Discover",
		gloss:         "発見",
		categoryGloss: "発見",
		code:          "DISCOVER",
	}

	switch {
	case a.desktopSelected != "":
		name := a.desktopSelected
		cat := ""
		code := a.desktopSelected
		for _, e := range a.desktopEntries {
			if e.ID() == a.desktopSelected {
				name = e.Name
				cat = e.Category
				code = e.Release.ID
				break
			}
		}
		meta.number = "01"
		meta.where = "Customisation  /  " + name
		meta.gloss = desktopCategoryGloss(cat)
		meta.categoryGloss = "装飾"
		meta.code = code
	case a.view == "desktop:installed":
		meta.number = "03.3"
		meta.where = "Library  /  Installed desktop"
		meta.gloss = "構成"
		meta.categoryGloss = "蔵書"
		meta.code = "INSTALLED"
	case isDesktopView(a.view):
		cat := strings.TrimPrefix(a.view, desktopPrefix)
		if cat == "all" {
			meta.number = "01.1"
			meta.where = "Customisation  /  Browse all"
			meta.gloss = "一覧"
			meta.categoryGloss = "装飾"
			meta.code = "CUSTOMISE"
		} else {
			idx := 0
			for i, c := range desktopcatalog.Categories {
				if c.ID == cat {
					idx = i + 2
					break
				}
			}
			meta.number = fmt.Sprintf("01.%d", max(1, idx))
			meta.where = "Customisation  /  " + desktopViewLabel(a.view)
			meta.gloss = desktopCategoryGloss(cat)
			meta.categoryGloss = "装飾"
			meta.code = cat
		}
	case a.selectedID != "":
		name := a.selectedID
		if a.catalog != nil {
			if item, ok := a.catalog.App(a.selectedID); ok {
				name = item.Name
			}
		}
		meta.number = "02"
		meta.where = "Software  /  " + name
		meta.gloss = "詳細"
		meta.categoryGloss = "導入"
		meta.code = a.selectedID
	case a.view == viewCreators:
		meta.number = "01"
		meta.where = "Creators"
		if a.creatorName != "" {
			meta.where += "  /  " + a.creatorName
		}
		meta.code = "CREATORS"
	case a.view == viewBrowse:
		meta.categoryGloss = "導入"
		switch a.source {
		case "nix-flake":
			meta.number = "02.2"
			meta.where = "Software  /  Ryoku apps"
			meta.gloss = "特製"
			meta.code = "RYOKUAPPS"
		case "nix-profile":
			meta.number = "02.3"
			meta.where = "Software  /  Nixpkgs"
			meta.gloss = "雪片"
			meta.code = "NIXPKGS"
		case "flatpak":
			meta.number = "02.4"
			meta.where = "Software  /  Flatpak"
			meta.gloss = "扁平"
			meta.code = "FLATPAK"
		default:
			meta.number = "02.1"
			meta.where = "Software  /  Browse all"
			meta.gloss = "導入"
			meta.code = "SOFTWARE"
		}
	case a.view == viewInstalled:
		meta.number = "03.1"
		meta.where = "Library  /  Installed apps"
		meta.gloss = "済"
		meta.categoryGloss = "蔵書"
		meta.code = "APPS"
	case a.view == viewUpdates:
		meta.number = "03.2"
		meta.where = "Library  /  Updates"
		meta.gloss = "更新"
		meta.categoryGloss = "蔵書"
		meta.code = "UPDATES"
	case a.view == viewPreferences:
		meta.number = "04"
		meta.where = "Settings"
		meta.gloss = "設定"
		meta.categoryGloss = "設定"
		meta.code = "PREFS"
	}

	if !desktopLook.Gloss {
		meta.gloss = ""
		meta.categoryGloss = ""
	}

	nav := a.marketNavigation()
	at, total := 0, 0
	for _, entry := range nav {
		if entry.heading {
			continue
		}
		total++
		if a.navSelected(entry) {
			at = total
		}
	}
	if a.view == viewPreferences {
		total++
		at = total
	} else {
		total++
	}
	meta.ordinalAt = at
	meta.ordinalOf = total
	return meta
}

func (a *App) sheetScrollProgress() float32 {
	var pos layout.Position
	switch {
	case a.desktopSelected != "":
		pos = a.desktopDetailList.Position
	case a.view == "desktop:installed" || isDesktopView(a.view):
		pos = a.desktopList.Position
	case a.selectedID != "":
		pos = a.detailList.Position
	case a.view == viewCreators:
		pos = a.creatorList.Position
	case a.view == viewDiscover:
		pos = a.storefrontList.Position
	case a.view == viewBrowse || a.view == viewInstalled || a.view == viewUpdates:
		pos = a.list.Position
	default:
		return -1
	}
	if !pos.BeforeEnd && pos.First == 0 && pos.Offset <= 0 {
		return -1
	}
	if !pos.BeforeEnd {
		return 1
	}
	if pos.Count <= 0 {
		return 0
	}
	p := float32(pos.First) / float32(max(1, pos.First+pos.Count))
	return max(0, min(1, p))
}

func (a *App) headerSpecFacts() []sheetSpecFact {
	distro := strings.ToUpper(string(a.selected))
	if distro == "" || distro == string(model.DistroUnknown) {
		distro = "LINUX"
	}
	switch {
	case a.view == viewDiscover:
		if !a.sourceChoices().Customisations {
			return []sheetSpecFact{{label: "APPS", value: formatCount(a.catalogTotal)}, {label: "INSTALLED", value: kit.Pad2(a.visibleInstalledCount(false))}, {label: "HOST", value: distro}}
		}
		subshells := 0
		components := 0
		for _, e := range a.desktopEntries {
			if e.ProductCategory() != "subshells" {
				continue
			}
			if e.Part == "" {
				subshells++
			} else {
				components++
			}
		}
		return []sheetSpecFact{
			{label: "SUBSHELLS", value: kit.Pad2(subshells)},
			{label: "COMPONENTS", value: fmt.Sprintf("%d", components)},
			{label: "INSTALLED", value: kit.Pad2(len(a.desktopReceipts)), lit: len(a.desktopReceipts) > 0},
			{label: "HOST", value: distro},
		}
	case a.view == "desktop:installed":
		allItems := a.prepareInstalledReceipts(a.query.Text())
		updates, subshells, packs := 0, 0, 0
		for _, item := range allItems {
			if item.hasUpdate {
				updates++
			}
			switch item.baseBucket {
			case "subshells":
				subshells++
			case "components":
				packs++
			}
		}
		return []sheetSpecFact{
			{label: "COLLECTIONS", value: kit.Pad2(len(a.desktopReceipts))},
			{label: "UPDATES", value: kit.Pad2(updates), lit: updates > 0},
			{label: "SUBSHELLS", value: kit.Pad2(subshells)},
			{label: "PACKS", value: kit.Pad2(packs)},
		}
	case isDesktopView(a.view):
		cat := strings.TrimPrefix(a.view, desktopPrefix)
		if cat == "all" {
			cat = ""
		}
		entries := desktopcatalog.BrowseFilter(a.desktopEntries, cat, a.query.Text())
		return []sheetSpecFact{
			{label: "LISTINGS", value: fmt.Sprintf("%d", len(entries))},
			{label: "INSTALLED", value: kit.Pad2(len(a.desktopReceipts)), lit: len(a.desktopReceipts) > 0},
			{label: "HOST", value: distro},
		}
	case a.view == viewBrowse:
		a.ensureDiscoverCache()
		return []sheetSpecFact{
			{label: "CATALOGUE", value: formatCount(a.discoverCount)},
			{label: "SOURCE", value: strings.ToUpper(softwareViewLabel(a.source))},
			{label: "INSTALLED", value: fmt.Sprintf("%d", a.visibleInstalledCount(false)), lit: a.visibleInstalledCount(false) > 0},
		}
	case a.view == viewInstalled:
		return []sheetSpecFact{
			{label: "APPS", value: fmt.Sprintf("%d", a.visibleInstalledCount(false))},
			{label: "UPDATES", value: fmt.Sprintf("%d", a.visibleInstalledCount(true)), lit: a.visibleInstalledCount(true) > 0},
			{label: "HOST", value: distro},
		}
	case a.view == viewUpdates:
		return []sheetSpecFact{
			{label: "PENDING", value: fmt.Sprintf("%d", a.visibleInstalledCount(true)), lit: a.visibleInstalledCount(true) > 0},
			{label: "INSTALLED", value: fmt.Sprintf("%d", a.visibleInstalledCount(false))},
			{label: "HOST", value: distro},
		}
	case a.view == viewPreferences:
		return []sheetSpecFact{
			{label: "HOST", value: distro},
			{label: "DESIGN", value: strings.ToUpper(desktopLook.Design.String())},
			{label: "GLOSS", value: choose(desktopLook.Gloss, "ON", "OFF")},
		}
	default:
		return nil
	}
}

func drawSpecFacts(gtx layout.Context, th *material.Theme, facts []sheetSpecFact) layout.Dimensions {
	if len(facts) == 0 {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, len(facts)*2)
	for i, fact := range facts {
		fact := fact
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(18)}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			valInk := colors.bright
			if fact.lit {
				valInk = colors.accent
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(monoLabel(th, 11, fact.label, colors.dim).Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
				layout.Rigid(monoMediumLabel(th, 11, fact.value, valInk).Layout),
			)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func drawTategaki(gtx layout.Context, th *material.Theme, gloss, categoryGloss string) layout.Dimensions {
	if gloss == "" {
		return layout.Dimensions{}
	}
	var children []layout.FlexChild
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		w := max(1, gtx.Dp(1))
		h := gtx.Dp(18)
		paint.FillShape(gtx.Ops, colors.accent, clip.Rect(image.Rect(0, 0, w, h)).Op())
		return layout.Dimensions{Size: image.Pt(w, h)}
	}))
	for _, r := range gloss {
		ch := string(r)
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return jpLabel(th, 18, ch, colors.subtle).Layout(gtx)
			}),
		)
	}
	if categoryGloss != "" && categoryGloss != gloss {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(3)
				paint.FillShape(gtx.Ops, colors.dim, clip.Rect(image.Rect(0, 0, s, s)).Op())
				return layout.Dimensions{Size: image.Pt(s, s)}
			}),
		)
		for _, r := range categoryGloss {
			ch := string(r)
			children = append(children,
				layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return jpLabel(th, 11, ch, colors.dim).Layout(gtx)
				}),
			)
		}
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (a *App) ruledSectionHead(gtx layout.Context, title, mark string) layout.Dimensions {
	titleGtx := gtx
	titleGtx.Constraints.Min = image.Point{}
	titleRec := op.Record(gtx.Ops)
	titleDims := heading(a.theme, 18, title, colors.bright).Layout(titleGtx)
	titleCall := titleRec.Stop()
	titleCall.Add(gtx.Ops)

	width := max(gtx.Constraints.Max.X, titleDims.Size.X)
	end := width
	if mark != "" {
		markGtx := gtx
		markGtx.Constraints.Min = image.Point{}
		markRec := op.Record(gtx.Ops)
		markDims := monoLabel(a.theme, 11, mark, colors.dim).Layout(markGtx)
		markCall := markRec.Stop()
		end = width - markDims.Size.X
		off := op.Offset(image.Pt(end, max(0, (titleDims.Size.Y-markDims.Size.Y)/2))).Push(gtx.Ops)
		markCall.Add(gtx.Ops)
		off.Pop()
		end -= gtx.Dp(12)
	}
	start := titleDims.Size.X + gtx.Dp(12)
	if end > start {
		hair := max(1, gtx.Dp(unit.Dp(tokens.SizeHairline)))
		top := titleDims.Size.Y / 2
		paint.FillShape(gtx.Ops, colors.line, clip.Rect(image.Rect(start, top, end, top+hair)).Op())
	}
	return layout.Dimensions{Size: image.Pt(width, titleDims.Size.Y), Baseline: titleDims.Baseline}
}

func drawCornerTicks(gtx layout.Context, size image.Point, ink color.NRGBA) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	arm := gtx.Dp(10)
	hair := max(1, gtx.Dp(1))
	for i := 0; i < 4; i++ {
		atRight := i%2 == 1
		atBottom := i > 1
		x := 0
		if atRight {
			x = size.X - arm
		}
		y := 0
		if atBottom {
			y = size.Y - arm
		}
		hy := y
		if atBottom {
			hy = y + arm - hair
		}
		vx := x
		if atRight {
			vx = x + arm - hair
		}
		paint.FillShape(gtx.Ops, ink, clip.Rect(image.Rect(x, hy, x+arm, hy+hair)).Op())
		paint.FillShape(gtx.Ops, ink, clip.Rect(image.Rect(vx, y, vx+hair, y+arm)).Op())
	}
}

var code39Glyphs = map[rune]string{
	'0': "bwbWBwBwb", '1': "BwbWbwbwB", '2': "bwBWbwbwB", '3': "BwBWbwbwb",
	'4': "bwbWBwbwB", '5': "BwbWBwbwb", '6': "bwBWBwbwb", '7': "bwbWbwBwB",
	'8': "BwbWbwBwb", '9': "bwBWbwBwb", 'A': "BwbwbWbwB", 'B': "bwBwbWbwB",
	'C': "BwBwbWbwb", 'D': "bwbwBWbwB", 'E': "BwbwBWbwb", 'F': "bwBwBWbwb",
	'G': "bwbwbWBwB", 'H': "BwbwbWBwb", 'I': "bwBwbWBwb", 'J': "bwbwBWBwb",
	'K': "BwbwbwbWB", 'L': "bwBwbwbWB", 'M': "BwBwbwbWb", 'N': "bwbwBwbWB",
	'O': "BwbwBwbWb", 'P': "bwBwBwbWb", 'Q': "bwbwbwBWB", 'R': "BwbwbwBWb",
	'S': "bwBwbwBWb", 'T': "bwbwBwBWb", 'U': "BWbwbwbwB", 'V': "bWBwbwbwB",
	'W': "BWBwbwbwb", 'X': "bWbwBwbwB", 'Y': "BWbwBwbwb", 'Z': "bWBwBwbwb",
	'-': "bWbwbwBwB", '.': "BWbwbwBwb", ' ': "bWBwbwBwb", '*': "bWbwBwBwb",
}

func drawCode39Barcode(gtx layout.Context, text string, ink color.NRGBA, barHeight, unitDp int) layout.Dimensions {
	clean := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if _, ok := code39Glyphs[r]; ok && r != '*' {
			return r
		}
		return '-'
	}, text)
	if len(clean) > 14 {
		clean = clean[:14]
	}
	coded := "*" + clean + "*"
	h := max(1, gtx.Dp(unit.Dp(barHeight)))
	u := max(1, gtx.Dp(unit.Dp(unitDp)))
	x := 0
	for _, ch := range coded {
		g, ok := code39Glyphs[ch]
		if !ok {
			continue
		}
		for _, bar := range g {
			w := u
			if bar == 'B' || bar == 'W' {
				w = 3 * u
			}
			if bar == 'b' || bar == 'B' {
				paint.FillShape(gtx.Ops, ink, clip.Rect(image.Rect(x, 0, x+w, h)).Op())
			}
			x += w
		}
		x += u
	}
	return layout.Dimensions{Size: image.Pt(x, h)}
}

func (a *App) footerStatus() (string, color.NRGBA) {
	if a.catalogLoading {
		return "Syncing catalogue", colors.subtle
	}
	if a.scanBusy {
		return "Checking installed applications", colors.subtle
	}
	if a.busy {
		return "Working", colors.subtle
	}
	if a.statusBad && a.status != "" {
		return a.status, colors.bad
	}
	if a.desktopSynced && a.sourceChoices().Customisations {
		return "RYOSTORE · SYNCED", colors.dim
	}
	rev := desktopcatalog.Revision()
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if rev != "" {
		return "RYOSTORE · REV " + strings.ToUpper(rev), colors.dim
	}
	return "RYOSTORE", colors.dim
}

func (a *App) sheetColophon(gtx layout.Context, meta sheetPageMeta) layout.Dimensions {
	status, statusColor := a.footerStatus()
	activeWork := a.catalogLoading || a.scanBusy || a.busy || a.desktopJob != ""
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := monoLabel(a.theme, 10, status, statusColor)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !desktopLook.Gloss || gtx.Constraints.Max.X < gtx.Dp(480) {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: unit.Dp(14)}.Layout(gtx, jpLabel(a.theme, 11, "力と美のために", colors.dim).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawCode39Barcode(gtx, meta.code, colors.dim, 9, 1)
			}),
		)
	}
	if !activeWork {
		return row(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return drawActivityShimmer(gtx, gtx.Constraints.Max.X, colors.accent)
			})
		}),
		layout.Rigid(row),
	)
}
