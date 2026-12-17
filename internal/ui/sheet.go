package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// sheetPageMeta is where a page stands in the tree. A page outside it has no
// number.
type sheetPageMeta struct {
	number, where, gloss string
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

func (a *App) currentSheetMeta() sheetPageMeta {
	var meta sheetPageMeta
	folder, row, ok := a.openRow()
	switch {
	case a.searching():
		return sheetPageMeta{where: "Search / “" + strings.TrimSpace(a.query.Text()) + "”"}
	case a.view == viewPreferences:
		meta = sheetPageMeta{number: "07", where: "Settings", gloss: "設定"}
	case !ok:
		meta.where = "Browse all"
	case len(folder.rows) == 0:
		meta = sheetPageMeta{number: folder.numeral, where: folder.title, gloss: folder.gloss}
	default:
		at := slices.IndexFunc(folder.rows, func(r treeRowSpec) bool { return r.id == row.id })
		meta = sheetPageMeta{number: fmt.Sprintf("%s.%d", folder.numeral, at+1), where: folder.title + " / " + row.title, gloss: folder.gloss}
		if isDesktopView(a.view) && a.view != desktopPrefix+"installed" {
			meta.gloss = desktopCategoryGloss(strings.TrimPrefix(a.view, desktopPrefix))
		}
	}
	if a.view == viewCreators && a.creatorSelected != "" {
		meta.where += " / " + a.creatorName
	}
	if a.desktopSelected != "" {
		for _, e := range a.desktopEntries {
			if e.ID() == a.desktopSelected {
				meta.where += " / " + e.Name
				break
			}
		}
	} else if a.selectedID != "" && a.catalog != nil {
		if item, ok := a.catalog.App(a.selectedID); ok {
			meta.where += " / " + item.Name
		}
	}
	if !desktopLook.Gloss {
		meta.gloss = ""
	}
	return meta
}

func (a *App) sheetScrollProgress() float32 {
	var pos layout.Position
	switch {
	case a.searching():
		pos = a.searchList.Position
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
	case a.view == viewBrowse || a.view == viewInstalled || a.view == viewUpdates || a.view == viewDownloads || a.view == viewDevApps:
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
	if a.statusBad && a.status != "" {
		return a.status, colors.bad
	}
	return "", colors.dim
}
