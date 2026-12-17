package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/metadata"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// Every page lays out in every style, wide and narrow, and no two buttons on
// a page run into each other.
func TestPagesLayOutInEveryStyle(t *testing.T) {
	files := newDesktopFiles(t)
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]func(*App){
		"discover":  func(a *App) { a.view = viewDiscover },
		"browse":    func(a *App) {},
		"category":  func(a *App) { a.view = desktopPrefix + "subshells" },
		"desktop":   func(a *App) { a.view = desktopPrefix + "installed" },
		"sources":   func(a *App) { a.sourcesOpen = true },
		"nothing":   func(a *App) { a.query.SetText("zzzz") },
		"app":       func(a *App) { a.selectedID = "blender" },
		"component": func(a *App) { a.openDesktopEntry(entries[0], time.Now()) },
		"catalogue": func(a *App) { a.view = desktopPrefix + "all" },
		"creators":  func(a *App) { a.view = viewCreators },
		"installed": func(a *App) { a.view = viewInstalled },
		"updates":   func(a *App) { a.view = viewUpdates },
		"settings":  func(a *App) { a.view = viewPreferences },
		"setup":     func(a *App) { a.view, a.welcome, a.welcomeStep = viewWelcome, true, 2 },
	}
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		for _, size := range []image.Point{{X: 1280, Y: 820}, {X: 760, Y: 600}} {
			for name, open := range pages {
				t.Run(fmt.Sprintf("%v/%d/%s", style, size.X, name), func(t *testing.T) {
					a := storefrontFixture(t)
					files.write(t, "shell.json", "")
					t.Setenv("LITHIC_DESIGN", style.String())
					applyDesktop(lithicpalette.ReadDesktop())
					a.sourceButtons, a.navButtons, a.providerButtons = map[string]*kit.Click{}, map[string]*kit.Click{}, map[string]*kit.Click{}
					a.desktopEntries = entries
					a.reducedMotion.Value = true
					// pictures at hand, so nothing is fetched
					pixel := paint.NewImageOp(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
					for _, app := range a.catalog.All() {
						a.images[app.ID] = pixel
						a.screenshots[app.ID] = map[int]paint.ImageOp{0: pixel, 1: pixel, 2: pixel}
					}
					a.metadata, a.variantSelection = map[string]metadata.FlathubApp{"blender": {}}, map[string]int{}
					app, _ := a.catalog.App("blender")
					a.installed = []service.Installed{{App: app}}
					open(a)
					var router input.Router
					var ops op.Ops
					for range 2 {
						ops.Reset()
						a.layout(layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)})
						router.Frame(&ops)
					}
					if name == "sources" {
						return // a menu lies over the page
					}
					var buttons []input.SemanticDesc
					// walk keeps the innermost things to press and reports whether it met any
					var walk func(node input.SemanticNode, seen image.Rectangle) bool
					walk = func(node input.SemanticNode, seen image.Rectangle) bool {
						seen = seen.Intersect(node.Desc.Bounds)
						met := false
						for _, child := range node.Children {
							met = walk(child, seen) || met
						}
						if met || seen.Empty() || node.Desc.Gestures&input.ClickGesture == 0 {
							return met
						}
						node.Desc.Bounds = seen
						for _, other := range buttons {
							if hit := seen.Intersect(other.Bounds); !hit.Empty() {
								t.Errorf("%q %v runs into %q %v", node.Desc.Label, seen, other.Label, other.Bounds)
							}
						}
						buttons = append(buttons, node.Desc)
						return true
					}
					walk(router.AppendSemantics(nil)[0], image.Rectangle{Max: size})
					if len(buttons) == 0 {
						t.Error("the page has no buttons")
					}
				})
			}
		}
	}
}

// A count at the end of a sidebar row leaves room for the row's name.
func TestNavCountLeavesRoomForTheName(t *testing.T) {
	storefrontFixture(t)
	row := image.Pt(240, 48)
	got := navCount(layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(row)}, colors.subtle, "11")
	if got.Size.X == 0 || got.Size.X > row.X/4 {
		t.Errorf("the count takes %d of %d", got.Size.X, row.X)
	}
}
