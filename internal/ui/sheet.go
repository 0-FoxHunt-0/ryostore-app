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

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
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

func desktopCategoryGloss(id string) string {
	switch id {
	case "subshells":
		return "殻"
	case "bar":
		return "帯"
	case "rice":
		return "装い"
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

func (a *App) ruledSectionHead(gtx layout.Context, title, mark string) layout.Dimensions {
	if !engraved() {
		return heading(a.theme, 18, title, colors.bright).Layout(gtx)
	}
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
	if size.X <= 0 || size.Y <= 0 || !engraved() {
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
	return "", colors.dim
}
