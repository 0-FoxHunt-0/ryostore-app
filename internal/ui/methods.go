package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

var iconChosen = kit.Icon(symbols.Check)

func methodName(kind model.ProviderKind) string {
	switch kind {
	case model.ProviderNixFlake:
		return "Nix flake"
	case model.ProviderNixProfile:
		return "Nix profile"
	case model.ProviderNixConfig:
		return "Nix configuration"
	case model.ProviderFlatpak:
		return "Flatpak"
	case model.ProviderAppImage:
		return "AppImage"
	case "":
		return "Automatic"
	default:
		return kind.DisplayName()
	}
}

func methodDescription(kind model.ProviderKind) string {
	switch kind {
	case model.ProviderNixFlake:
		return "Install from a pinned flake into a separate Ryostore profile."
	case model.ProviderNixProfile:
		return "Install in your user profile without rebuilding NixOS."
	case model.ProviderNixConfig:
		return "Add to your NixOS configuration. Rebuild when you choose."
	case model.ProviderFlatpak:
		return "Isolated applications from Flathub."
	case model.ProviderAppImage:
		return "Portable applications managed for your user."
	case "":
		return "Use a compatible recommended source for each application."
	default:
		return "Use this application's supported installation source."
	}
}

func (a *App) providerEnabled(kind model.ProviderKind) bool {
	choices := a.sourceChoices()
	switch kind {
	case model.ProviderNixFlake:
		return choices.Apps && a.selected == model.DistroNixOS
	case model.ProviderNixProfile:
		return choices.Nix
	case model.ProviderNixConfig:
		return choices.Nix && a.selected == model.DistroNixOS
	case model.ProviderFlatpak:
		return choices.Flatpak
	default:
		return false
	}
}

func (a *App) variantEnabled(variant model.Variant) bool {
	if catalog.CommunityVariant(variant) {
		return a.sourceChoices().Apps
	}
	if variant.Official && variant.FlakeRef == catalog.HyperionAppsFlake {
		return a.sourceChoices().Apps
	}
	return a.providerEnabled(variant.Kind)
}

func (a *App) methodAvailable(variant model.Variant) bool {
	if !a.variantEnabled(variant) {
		return false
	}
	if variant.Kind == model.ProviderNixConfig {
		return a.selected == model.DistroNixOS
	}
	return a.service != nil && a.service.VariantAvailable(a.selected, variant)
}

func (a *App) preferenceAvailable(kind model.ProviderKind) bool {
	if kind == "" {
		return true
	}
	if !a.providerEnabled(kind) && !(kind == model.ProviderNixProfile && a.sourceChoices().Apps) {
		return false
	}
	if kind == model.ProviderNixConfig {
		return a.selected == model.DistroNixOS
	}
	if a.service == nil {
		return false
	}
	if kind == model.ProviderAppImage || kind == model.ProviderNixFlake {
		_, ok := a.service.Backend(kind)
		return ok
	}
	return a.service.VariantAvailable(a.selected, model.Variant{Kind: kind})
}

func (a *App) methodControl(item model.Application, index int) *kit.Click {
	if a.providerButtons == nil {
		a.providerButtons = map[string]*kit.Click{}
	}
	key := fmt.Sprintf("%s:%s:%d", item.ID, a.selected, index)
	click := a.providerButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.providerButtons[key] = click
	}
	return click
}

func (a *App) updateMethodSelection(gtx layout.Context, item model.Application) {
	for index, variant := range item.Variants[a.selected] {
		if a.methodControl(item, index).Clicked(gtx) && !a.busy && a.methodAvailable(variant) {
			a.variantSelection[item.ID] = index
			a.pending = nil
			a.showConfig = false
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (a *App) methodOption(gtx layout.Context, item model.Application, index int, selected bool) layout.Dimensions {
	variant := item.Variants[a.selected][index]
	available := a.methodAvailable(variant)
	click := a.methodControl(item, index)
	if !available || a.busy {
		gtx = gtx.Disabled()
	}
	key := fmt.Sprintf("method:%s:%s:%d", item.ID, a.selected, index)
	if a.methodMotion == nil {
		a.methodMotion = map[string]*anim.Tween{}
	}
	tw := a.methodMotion[key]
	if tw == nil {
		tw = &anim.Tween{Ease: ease}
		a.methodMotion[key] = tw
	}
	tw.Duration = took(200*time.Millisecond, sharedTheme.Spec().Motion.Select)
	target := float32(0)
	if selected {
		target = 1
	} else if available && (lit(gtx, click)) {
		target = 0.45
	}
	tw.Set(gtx, target)
	p := target
	if !a.motionReduced() {
		p = tw.Value(gtx)
	}
	bg := blendColor(colors.surface2, colors.accent, float64(p)*0.11)
	border := blendColor(mediaBorder(), colors.accent, float64(p))
	return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(methodName(variant.Kind) + ". " + methodDescription(variant.Kind)).Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			semantic.EnabledOp(available).Add(gtx.Ops)
			return a.hoverLift(gtx, key, click, func(gtx layout.Context) layout.Dimensions {
				dims := cutPanel(gtx, bg, border, 8, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(unit.Dp(13)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						detail := methodDescription(variant.Kind)
						name := methodName(variant.Kind)
						if catalog.CommunityVariant(variant) {
							name = "Upstream Nix flake"
							detail = "Install directly from the developer’s flake into your user Nix profile."
						}
						if !available {
							detail = "Not available on this system."
						}
						words := func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(heading(a.theme, unit.Sp(14), name, chooseColor(available, colors.bright, colors.subtle)).Layout),
								layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
								layout.Rigid(label(a.theme, unit.Sp(12), detail, colors.subtle).Layout),
							)
						}
						if !selected || engraved() {
							return words(gtx)
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, words), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
							return kit.IconIn(sharedTheme, iconChosen).Layout(gtx, colors.accent)
						}))
					})
				})
				if selected && !engraved() {
					kit.StrokePart(gtx, sharedTheme, image.Rectangle{Max: dims.Size}, sharedTheme.Spec().Corner.Card, colors.accent)
				}
				return dims
			})
		})
	})
}

func preferredFallbackText(preferred model.ProviderKind, actual model.ProviderKind) string {
	if preferred == "" || preferred == actual {
		return ""
	}
	return methodName(preferred) + " is unavailable for this application. Using " + methodName(actual) + " instead."
}
