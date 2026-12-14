package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) galleryThumbButton(id string, index int) *kit.Click {
	if a.galleryThumbButtons == nil {
		a.galleryThumbButtons = map[string]*kit.Click{}
	}
	key := fmt.Sprintf("%s:%d", id, index)
	click := a.galleryThumbButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.galleryThumbButtons[key] = click
	}
	return click
}

func (a *App) appCategoryLabel(item model.Application) string {
	if len(item.Categories) > 0 && item.Categories[0] != "" {
		return item.Categories[0]
	}
	if item.Ecosystem != nil {
		return "Ryoku"
	}
	return "Application"
}

func (a *App) similarApplications(item model.Application) []model.Application {
	if a.catalog == nil {
		return nil
	}
	cat := a.appCategoryLabel(item)
	res := a.catalog.BrowseFor(a.selected, "", cat, a.browseProviders(), false)
	var out []model.Application
	for _, cand := range res.Apps {
		if cand.ID == item.ID || cand.ID == "ryoku:ryostore" || !a.softwareVisible(cand) {
			continue
		}
		out = append(out, cand)
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func (a *App) applicationDetail(gtx layout.Context, item model.Application) layout.Dimensions {
	a.loadMetadata(item)
	display := a.enriched(item)
	variants := item.Variants[a.selected]
	a.updateMethodSelection(gtx, item)
	selected, ok := a.variantSelection[item.ID]
	if !ok || selected < 0 || selected >= len(variants) {
		selected = a.defaultVariant(item)
		a.variantSelection[item.ID] = selected
	}

	if a.backButton.Clicked(gtx) {
		a.selectedID = ""
		a.pending = nil
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}

	catLabel := a.appCategoryLabel(item)
	sourceLabel := caps("Unavailable")
	var activeVariant model.Variant
	hasVariant := selected >= 0 && selected < len(variants)
	if hasVariant {
		activeVariant = variants[selected]
		sourceLabel = caps(methodName(activeVariant.Kind))
		if catalog.CommunityVariant(activeVariant) {
			sourceLabel = caps("Upstream Nix flake")
		}
	} else if item.Ecosystem != nil && !item.Supports(a.selected) {
		sourceLabel = caps(item.Ecosystem.Status)
	}

	installed := a.appInstalled(item.ID)
	similar := a.similarApplications(item)
	indices := a.screenshotIndices(item.ID)

	a.loadLocalPreview(item.ID)
	indices = a.screenshotIndices(item.ID)
	heroCard := func(gtx layout.Context) layout.Dimensions {
		dev := display.Developer
		version := ""
		if hasVariant && activeVariant.Version != "" {
			version = "v" + activeVariant.Version
		}

		return a.listingHero(gtx, item.ID, display.Name, dev, version, len(indices), func(gtx layout.Context, index int, fit widget.Fit) layout.Dimensions {
			if index < len(indices) {
				if shot, ok := a.screenshot(item.ID, indices[index]); ok {
					return widget.Image{Src: shot, Fit: fit, Position: layout.Center}.Layout(gtx)
				}
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.applicationIcon(gtx, item, 124)
			})
		}, func(gtx layout.Context) layout.Dimensions { return a.heroControl(gtx, &a.backButton, "← Back") })
	}

	aboutBlock := func(gtx layout.Context) layout.Dimensions {
		return a.staggerReveal(gtx, a.appDetailMotionStart, 2, 0, 14, 280*time.Millisecond, 50*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
			return a.applicationAbout(gtx, display)
		})
	}

	similarBlock := func(colGTX layout.Context) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if len(similar) == 0 {
				return layout.Dimensions{}
			}
			return a.staggerReveal(gtx, a.appDetailMotionStart, 3, 0, 14, 280*time.Millisecond, 50*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
				cols := 2
				if colGTX.Constraints.Max.X < colGTX.Dp(500) {
					cols = 1
				}
				var gridRows []layout.FlexChild
				for start := 0; start < len(similar); start += cols {
					end := min(len(similar), start+cols)
					slice := similar[start:end]
					gridRows = append(gridRows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						var kids []layout.FlexChild
						for c := 0; c < cols; c++ {
							c := c
							kids = append(kids, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if c >= len(slice) {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								right := unit.Dp(10)
								if c == cols-1 {
									right = 0
								}
								return layout.Inset{Right: right, Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.similarAppCard(gtx, slice[c])
								})
							}))
						}
						return layout.Flex{}.Layout(gtx, kids...)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.ruledSectionHead(gtx, "Similar in "+catLabel, kit.Pad2(len(similar)))
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, gridRows...)
					}),
				)
			})
		}
	}

	actionCard := func(gtx layout.Context) layout.Dimensions {
		return cutPanel(gtx, colors.surface, mediaBorder(), 8, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				statusText := "Available"
				if item.Ecosystem != nil && item.Ecosystem.Independent && item.Supports(a.selected) && !a.service.VariantAvailable(a.selected, item.Variants[a.selected][0]) {
					statusText = "Requires Nix"
				}
				statusFg := colors.subtle
				statusBg := colors.surface2
				if installed {
					statusText = "Installed"
					statusFg = colors.ok
					statusBg = blendColor(colors.surface2, colors.ok, 0.14)
				} else if item.Ecosystem != nil && !item.Supports(a.selected) {
					statusText = item.Ecosystem.Status
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, monoMediumLabel(a.theme, 11, sourceLabel, colors.accent).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return statusBadge(gtx, a.theme, statusText, statusFg, statusBg)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !hasVariant || activeVariant.Package == "" {
							return layout.Dimensions{}
						}
						pkg := activeVariant.Package
						if catalog.CommunityVariant(activeVariant) {
							pkg = activeVariant.ProfileName
						}
						if activeVariant.Version != "" {
							pkg += " · v" + activeVariant.Version
						}
						return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := monoLabel(a.theme, 11, pkg, colors.dim)
							l.MaxLines = 1
							return l.Layout(gtx)
						})
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if item.Ecosystem != nil && item.Ecosystem.Independent && !item.Supports(a.selected) {
							if a.actionButton.Clicked(gtx) {
								openLink(item.Homepage)
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(label(a.theme, 12, item.Ecosystem.Reason, colors.subtle).Layout),
								layout.Rigid(layout.Spacer{Height: 12}.Layout),
								layout.Rigid(button(a.theme, &a.actionButton, "View project on GitHub", true).Layout),
							)
						}
						if item.Ecosystem != nil && !item.Supports(a.selected) {
							return label(a.theme, unit.Sp(12), item.Ecosystem.Reason, colors.subtle).Layout(gtx)
						}
						return a.actionArea(gtx, item, selected)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if item.Ecosystem != nil && item.Ecosystem.Independent && item.Supports(a.selected) {
							return layout.Inset{Top: 10}.Layout(gtx, label(a.theme, 12, "Independent project by "+item.Developer+". Requires the Nix package manager.", colors.subtle).Layout)
						}
						return layout.Dimensions{}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.transactionState(gtx, item)
					}),
				)
			})
		})
	}

	specsCard := func(gtx layout.Context) layout.Dimensions {
		dev := display.Developer
		if dev == "" {
			dev = "-"
		}
		host := a.selected.DisplayName()
		if engraved() {
			host = strings.ToUpper(string(a.selected))
		}
		if a.selected == "" {
			host = caps("Linux")
		}
		facts := []kit.Fact{
			{Label: "Category", Value: catLabel},
			{Label: "Developer", Value: dev},
		}
		if item.Ecosystem == nil || !item.Ecosystem.Independent {
			facts = append(facts, kit.Fact{Label: "Source", Value: sourceLabel, Mono: engraved()}, kit.Fact{Label: "Host", Value: host, Mono: engraved()})
		}
		return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(14)).Layout(gtx, kit.Facts(sharedTheme, facts))
		})
	}

	rows := []layout.Widget{heroCard}
	if strings.TrimSpace(display.Summary) != "" {
		rows = append(rows, label(a.theme, 14, display.Summary, colors.bright).Layout)
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(720) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(actionCard),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.installationPanel(gtx, item, selected) }),
			)
		}
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(0.56, actionCard),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
			layout.Flexed(0.44, func(gtx layout.Context) layout.Dimensions { return a.installationPanel(gtx, item, selected) }),
		)
	})
	rows = append(rows, specsCard)

	if strings.TrimSpace(display.Description) != "" && strings.TrimSpace(display.Description) != strings.TrimSpace(display.Summary) {
		rows = append(rows, aboutBlock)
	}
	if len(similar) > 0 {
		rows = append(rows, similarBlock(gtx))
	}
	return a.scrollList(gtx, &a.detailList, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		if i == 0 {
			return layout.Inset{Bottom: 14}.Layout(gtx, rows[i])
		}
		return layout.Inset{Left: 22, Right: 22, Bottom: 14}.Layout(gtx, rows[i])
	})
}

func (a *App) similarAppCard(gtx layout.Context, item model.Application) layout.Dimensions {
	a.loadIcon(item)
	click := a.cardClick(item)
	if click.Clicked(gtx) {
		a.openDetail(item)
		gtx.Execute(op.InvalidateCmd{})
	}
	hp := a.hoverProgress(gtx, "sim:"+item.ID, lit(gtx, click))
	bg := blendColor(colors.surface, colors.surface2, 0.35+0.45*float64(hp))
	border := blendColor(colors.line, colors.accent, float64(hp))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.hoverLift(gtx, "sim:"+item.ID, click, func(gtx layout.Context) layout.Dimensions {
			return cutPanel(gtx, bg, border, 6, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 40) }),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := mediumLabel(a.theme, unit.Sp(14), item.Name, colors.bright)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := label(a.theme, unit.Sp(11), item.Summary, colors.subtle)
									l.MaxLines = 1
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

func (a *App) applicationAbout(gtx layout.Context, item model.Application) layout.Dimensions {
	description := strings.TrimSpace(item.Description)
	if description == "" || description == strings.TrimSpace(item.Summary) {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "About", "OVERVIEW")
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(14)).Layout(gtx, label(a.theme, unit.Sp(13), description, colors.cream).Layout)
			})
		}),
	)
}

func (a *App) installationPanel(gtx layout.Context, item model.Application, selected int) layout.Dimensions {
	if item.Ecosystem != nil && !item.Supports(a.selected) {
		return layout.Dimensions{}
	}
	variants := item.Variants[a.selected]
	visibleCount := 0
	for i := range variants {
		if a.variantEnabled(variants[i]) {
			visibleCount++
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Sources", kit.Pad2(visibleCount))
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
	}
	for i := range variants {
		if !a.variantEnabled(variants[i]) {
			continue
		}
		i := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.methodOption(gtx, item, i, i == selected) }))
	}
	if len(variants) == 0 {
		children = append(children, layout.Rigid(label(a.theme, unit.Sp(13), "No compatible installation method is available.", colors.subtle).Layout))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if selected < 0 || selected >= len(variants) {
			return layout.Dimensions{}
		}
		variant := variants[selected]
		if variant.Kind == model.ProviderNixConfig && a.showConfig {
			return a.nixConfigGuide(gtx, variant)
		}
		text := strings.TrimSpace(preferredFallbackText(a.state.Data.PreferredProvider, variant.Kind) + "\n" + variant.Notes)
		if variant.Version != "" {
			text = strings.TrimSpace(text + "\nVersion " + variant.Version)
		}
		if text == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, label(a.theme, unit.Sp(12), text, colors.subtle).Layout)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// progressNote is a line about a change, over the style's own bar while it runs.
func (a *App) progressNote(gtx layout.Context, text string, ink color.NRGBA, running bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(label(a.theme, 12, text, ink).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !running || engraved() {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.BladeProgress{Fraction: -1, Active: true}.Layout(gtx, sharedTheme)
			})
		}),
	)
}

func (a *App) transactionState(gtx layout.Context, item model.Application) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.pending == nil || a.pending.AppID != item.ID {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.planPanel(gtx, *a.pending) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.transactionApp != item.ID {
				return layout.Dimensions{}
			}
			text := a.status
			if a.busy {
				text = "Working on this application…"
			}
			return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.progressNote(gtx, text, chooseColor(a.statusBad, colors.bad, colors.subtle), a.busy)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.failedPlan == nil || a.failedPlan.AppID != item.ID {
				return layout.Dimensions{}
			}
			if a.retryButton.Clicked(gtx) {
				plan := *a.failedPlan
				a.pending = &plan
			}
			return layout.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(button(a.theme, &a.retryButton, "Try again", false).Layout),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.switchLine(gtx, &a.transactionLogs, "Technical details")
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !a.transactionLogs.Value {
							return layout.Dimensions{}
						}
						l := label(a.theme, unit.Sp(12), a.transactionOutput, colors.subtle)
						l.MaxLines = 10
						return l.Layout(gtx)
					}),
				)
			})
		}),
	)
}
