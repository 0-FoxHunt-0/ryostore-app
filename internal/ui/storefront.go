package ui

import (
	"image"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) cardClick(item model.Application) *kit.Click {
	click := a.cardButtons[item.ID]
	if click == nil {
		click = new(kit.Click)
		a.cardButtons[item.ID] = click
	}
	return click
}

func (a *App) applicationIcon(gtx layout.Context, item model.Application, size unit.Dp) layout.Dimensions {
	a.loadIcon(item)
	gtx.Constraints.Min = image.Pt(gtx.Dp(size), gtx.Dp(size))
	gtx.Constraints.Max = gtx.Constraints.Min
	if icon, ok := a.artwork(item.ID); ok {
		return widget.Image{Src: icon, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	return layout.Center.Layout(gtx, heading(a.theme, unit.Sp(18), initials(item.Name), colors.subtle).Layout)
}

func (a *App) curatedApps(ids []string) []model.Application {
	apps := make([]model.Application, 0, len(ids))
	for _, id := range ids {
		if item, ok := a.catalog.App(id); ok && a.softwareVisible(item) {
			apps = append(apps, item)
		}
	}
	return apps
}

func (a *App) editorialStorefront(gtx layout.Context) layout.Dimensions {
	type discoverBlock struct {
		build func(mark string) layout.Widget
	}
	var blocks []discoverBlock
	if a.sourceChoices().Customisations && len(a.featuredDesktopEntries()) > 0 {
		blocks = append(blocks, discoverBlock{
			build: func(mark string) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions { return a.desktopCollectionWithMark(gtx, mark) }
			},
		})
	}
	if a.sourceChoices().Customisations {
		blocks = append(blocks, discoverBlock{
			build: func(mark string) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions { return a.componentDiscoveryWithMark(gtx, mark) }
			},
		})
	}
	if len(a.officialShowcaseApps()) > 0 {
		blocks = append(blocks, discoverBlock{build: func(mark string) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions { return a.officialShowcase(gtx, mark) }
		}})
	}
	for _, spec := range []struct {
		title string
		ids   []string
		flat  bool
	}{

		{"Creative tools", []string{"krita", "inkscape", "kdenlive", "obs-studio", "audacity", "io.github.mifi.losslesscut"}, false},
		{"Gaming", []string{"com.valvesoftware.Steam", "net.lutris.Lutris", "com.heroicgameslauncher.hgl", "com.usebottles.bottles", "org.prismlauncher.PrismLauncher", "godot"}, true},
		{"Everyday software", []string{"firefox", "libreoffice", "md.obsidian.Obsidian", "thunderbird", "com.vscodium.codium", "dev.zed.Zed"}, false},
	} {
		spec := spec
		if len(a.curatedApps(spec.ids)) == 0 {
			continue
		}
		blocks = append(blocks, discoverBlock{
			build: func(mark string) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return a.discoveryCollectionWithMark(gtx, spec.title, mark, spec.ids, spec.flat)
				}
			},
		})
	}
	sections := make([]layout.Widget, 0, len(blocks)+1)
	sections = append(sections, a.promotionalBanner)
	for i, b := range blocks {
		sections = append(sections, b.build(kit.Ordinal(i+1, len(blocks))))
	}
	return a.scrollList(gtx, &a.storefrontList, len(sections), func(gtx layout.Context, index int) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(28)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.staggerReveal(gtx, a.motionStart, index, 0, 14, 280*time.Millisecond, 42*time.Millisecond, sections[index])
		})
	})
}

func (a *App) discoveryCollectionWithMark(gtx layout.Context, title, mark string, ids []string, flat bool) layout.Dimensions {
	apps := a.curatedApps(ids)
	if len(apps) == 0 {
		return layout.Dimensions{}
	}
	cols := 3
	if flat {
		cols = 2
	}
	if gtx.Constraints.Max.X < gtx.Dp(unit.Dp(800)) {
		cols = 2
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, title, mark)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			for row := 0; row < (len(apps)+cols-1)/cols; row++ {
				row := row
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var children []layout.FlexChild
					for col := 0; col < cols; col++ {
						col := col
						index := row*cols + col
						children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if index >= len(apps) {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: choose(col < cols-1, unit.Dp(12), unit.Dp(0)), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.discoveryTile(gtx, apps[index], flat) })
						}))
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
	)
}

func (a *App) discoveryTile(gtx layout.Context, item model.Application, flat bool) layout.Dimensions {
	click := a.cardClick(item)
	if click.Clicked(gtx) {
		a.openDetail(item)
	}
	bg := colors.surface2
	if flat {
		bg = colors.bg
	}
	if lit(gtx, click) {
		bg = blendColor(bg, colors.accent, 0.07)
	}
	gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(102))
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(item.Name + ", " + item.Summary).Add(gtx.Ops)
		return a.hoverLift(gtx, item.ID, click, func(gtx layout.Context) layout.Dimensions {
			return roundedBackground(gtx, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 44) }),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									name := item.Name
									if item.Ecosystem != nil && !item.Supports(a.selected) {
										name += " · " + item.Ecosystem.Status
									}
									l := heading(a.theme, unit.Sp(15), name, colors.bright)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									text := item.Summary
									l := label(a.theme, unit.Sp(12), text, colors.subtle)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
							)
						}),
					)
				})
			})
		})
	})
}

func (a *App) navigate(view string) {
	if !a.viewEnabled(view) {
		view = a.landingView()
	}
	if a.view != view {
		a.promoDeadline = time.Time{}
		a.motionStart = time.Now()
	}
	a.motionFrom = a.view
	a.view = view
	if a.collapsedGroups != nil {
		if isDesktopView(view) && view != "desktop:installed" {
			delete(a.collapsedGroups, "group:custom")
		}
		if view == viewBrowse {
			delete(a.collapsedGroups, "group:software")
		}
		if view == viewInstalled || view == viewUpdates || view == "desktop:installed" {
			delete(a.collapsedGroups, "group:library")
		}
	}
	a.query.SetText("")
	a.lastQuery = ""
	a.source = sourceAll
	a.category = "All"
	a.selectedID = ""
	a.desktopSelected = ""
	a.creatorSelected = ""
	a.creatorName = ""
	a.creatorList.Position = layout.Position{}
	a.desktopList.Position = layout.Position{}
	a.desktopDetailList.Position = layout.Position{}
	a.pending = nil
	a.showConfig = false
	a.list.Position = layout.Position{}
	a.storefrontList.Position = layout.Position{}
	a.detailList.Position = layout.Position{}
	a.sourcesOpen = false
	if view == viewInstalled || view == viewUpdates {
		a.startScan(view == viewUpdates)
	}
}
