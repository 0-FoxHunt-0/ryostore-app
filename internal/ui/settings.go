package ui

import (
	"image"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/Ryoku-dev/ryostore-app/internal/updater"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// settingsColumnMax is the widest the page's column grows in Lithic, which keeps
// a settings page a readable column, centred, however wide the window is.
const settingsColumnMax = 960

const (
	rowStyle = iota
	rowStyleInUse
	rowMotion
	rowSourcesNote
	rowCustomisations
	rowApps
	rowNix
	rowFlatpak
	rowNixMissing
	rowSetup
	rowMethod
	rowUpdates
	rowCheck
	rowSharing
	rowInstallLog
	settingsRowCount
)

// settingsPage holds the controls of the Settings page. Every control takes its
// value from the application's state on each frame and writes it back the
// moment it is changed, so nothing waits for a Save; each change says so on a
// placard that offers Undo for reversible changes.
type settingsPage struct {
	rows                               [settingsRowCount]kit.SettingRow
	motion, updates, sharing           kit.Toggle
	viewLog                            kit.Plaque
	customisations, apps, nix, flatpak kit.Toggle
	method                             kit.Segmented
	openStyle, setup, check, nixCopy   kit.Plaque
	notices                            kit.Placard
	actions                            map[int]func()
	nixFound                           bool
	nixCheckedAt                       time.Time
}

// startDetached runs a program without waiting for it, the way a launcher does.
var startDetached = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// styleSettingsAvailable reports whether Ryoku Settings can be opened from
// here. It is looked up once: the answer does not change while the window is up.
var styleSettingsAvailable = sync.OnceValue(func() bool {
	_, err := exec.LookPath("ryoku-shell")
	return err == nil
})

// notify raises a placard for a change that was made, with Undo when the change
// can be taken back.
func (a *App) notify(now time.Time, text string, undo func()) {
	a.notice(now, text, choose(undo != nil, "Undo", ""), undo)
}

// notice raises a placard with a button of its own, or none.
func (a *App) notice(now time.Time, text, action string, do func()) {
	s := &a.settings
	id := s.notices.Push(now, text, action)
	if do != nil {
		if s.actions == nil || len(s.actions) > 32 {
			s.actions = map[int]func(){}
		}
		s.actions[id] = do
	}
}

// noticeLayer draws the placards over the whole window and does what the button
// of the one that was pressed says.
func (a *App) noticeLayer(gtx layout.Context) {
	s := &a.settings
	if id, ok := s.notices.Action(gtx); ok {
		if do := s.actions[id]; do != nil {
			delete(s.actions, id)
			do()
		}
	}
	s.notices.Layout(gtx, sharedTheme)
}

// commit changes the saved state and writes it, putting the old state back when
// the file cannot be written.
func (a *App) commit(change func(*state.Data)) bool {
	previous := a.state.Data
	change(&a.state.Data)
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = "Could not save that change: "+err.Error()+". Check that your home folder can be written to, then try again.", true
		return false
	}
	return true
}

func (a *App) savePreferredMethod(kind model.ProviderKind) bool {
	return a.commit(func(d *state.Data) { d.PreferredProvider = kind })
}

func (a *App) saveReducedMotion(on bool) bool {
	if !a.commit(func(d *state.Data) { d.Appearance.ReducedMotion = on }) {
		return false
	}
	a.reducedMotion.Value = on
	return true
}

// nixReady reports whether Nix is here, as it is on NixOS. The lookup walks
// PATH, so it is repeated at most every few seconds.
func (a *App) nixReady(now time.Time) bool {
	if a.host.Distro == model.DistroNixOS {
		return true
	}
	s := &a.settings
	if s.nixCheckedAt.IsZero() || now.Sub(s.nixCheckedAt) > 5*time.Second {
		s.nixFound, s.nixCheckedAt = catalog.NixAvailable(), now
	}
	return s.nixFound
}

// methodChoices are the installation methods this system offers, Automatic
// first. A method it cannot use is not listed, so nothing in the row is dead.
func (a *App) methodChoices() []model.ProviderKind {
	kinds := []model.ProviderKind{""}
	for _, kind := range []model.ProviderKind{model.ProviderNixFlake, model.ProviderFlatpak, model.ProviderNixConfig, model.ProviderNixProfile} {
		if a.preferenceAvailable(kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// settingsView is the Settings page: one centred column of ruled sections, each
// a slab of rows with its control at the far edge. A section whose subject is
// switched off is left out, and the rest are numbered again.
func (a *App) settingsView(gtx layout.Context) layout.Dimensions {
	th := sharedTheme
	updatesAvailable := a.pollUpdates(gtx)
	for _, row := range []int{rowMotion, rowSetup, rowMethod, rowCheck} {
		a.settings.rows[row].Last = true
	}
	parts := []func(gtx layout.Context, index, total int) layout.Dimensions{
		func(gtx layout.Context, index, total int) layout.Dimensions {
			return a.settingsAppearance(gtx, th, index, total)
		},
		func(gtx layout.Context, index, total int) layout.Dimensions {
			return a.settingsSources(gtx, th, index, total)
		},
	}
	if a.softwareEnabled() {
		parts = append(parts, func(gtx layout.Context, index, total int) layout.Dimensions {
			return a.settingsInstalling(gtx, th, index, total)
		})
	}
	parts = append(parts, func(gtx layout.Context, index, total int) layout.Dimensions {
		return a.settingsPrivacy(gtx, th, index, total)
	}, func(gtx layout.Context, index, total int) layout.Dimensions {
		return a.settingsUpdates(gtx, th, index, total, updatesAvailable)
	})
	sections := []layout.Widget{a.settingsHead}
	for i, part := range parts {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions { return part(gtx, i+1, len(parts)) })
	}
	sections = append(sections, layout.Spacer{Height: th.Sp.S5}.Layout)
	return a.scrollList(gtx, &a.detailList, len(sections), func(gtx layout.Context, index int) layout.Dimensions {
		return settingsColumn(gtx, sections[index])
	})
}

// settingsColumn centres a widget in a column no wider than settingsColumnMax
// and reports the full width, so the list scrolls from anywhere in the window.
func settingsColumn(gtx layout.Context, body layout.Widget) layout.Dimensions {
	full := gtx.Constraints.Max.X
	width := unit.Dp(settingsColumnMax)
	if !engraved() {
		width = unit.Dp(sharedTheme.Spec().Size.SettingsMediumMax)
	}
	column := min(full, gtx.Dp(width))
	child := gtx
	child.Constraints.Min.X, child.Constraints.Max.X = column, column
	defer op.Offset(image.Pt((full-column)/2, 0)).Push(gtx.Ops).Pop()
	dims := body(child)
	return layout.Dimensions{Size: image.Pt(full, dims.Size.Y)}
}

func (a *App) settingsHead(gtx layout.Context) layout.Dimensions {
	th := sharedTheme
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Text(th, th.T.Sentence, th.R.Fg, "Settings")),
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, "How Ryostore looks and where it finds software. Changes apply as you make them.")
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S5}.Layout),
	)
}

// settingsSlab lays rows in a standard slab. The rows add their own gap and
// hairline, so nothing is put between them.
func settingsSlab(gtx layout.Context, th *theme.Theme, rows ...layout.Widget) layout.Dimensions {
	return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := make([]layout.FlexChild, len(rows))
		for i, row := range rows {
			children[i] = layout.Rigid(row)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func settingsSection(gtx layout.Context, th *theme.Theme, title string, index, total int, rows ...layout.Widget) layout.Dimensions {
	return kit.SectionStyle{Title: title, Ruled: true, Mark: kit.Ordinal(index, total)}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return settingsSlab(gtx, th, rows...)
	})
}

// switchSpec describes one switch row.
type switchSpec struct {
	title, detail, unavailable string
	on                         bool
	first                      bool
	// modified marks a value that has moved off its default, which shows
	// "Changed" and the reset mark
	modified bool
}

type switchEvent struct {
	on                   bool
	changed, resetToggle bool
}

// switchRow lays out a row whose control is a switch. The whole row is the
// target, so the words can be pressed as well as the switch.
func switchRow(gtx layout.Context, th *theme.Theme, row *kit.SettingRow, toggle *kit.Toggle, spec switchSpec) (layout.Dimensions, switchEvent) {
	toggle.Value = spec.on
	row.Title, row.Detail, row.Unavailable = spec.title, spec.detail, spec.unavailable
	row.First, row.Changed, row.Activatable = spec.first, spec.modified, true
	var event switchEvent
	if row.Row.Clicked(gtx) && spec.unavailable == "" {
		toggle.Value = !toggle.Value
		event.changed = true
	}
	for row.Reset.Clicked(gtx) {
		event.resetToggle = true
	}
	dims := row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, th) })
	if toggle.Changed() {
		event.changed = true
	}
	event.on = toggle.Value
	return dims, event
}

func onOff(on bool) string { return choose(on, "on", "off") }

// -- 01 Appearance --

func (a *App) settingsAppearance(gtx layout.Context, th *theme.Theme, index, total int) layout.Dimensions {
	s := &a.settings
	motionRow := func(gtx layout.Context) layout.Dimensions {
		spec := switchSpec{
			title:    "Reduce motion",
			detail:   "Turns off transitions and hover movement in Ryostore",
			on:       a.reducedMotion.Value || desktopLook.ReduceMotion,
			modified: a.reducedMotion.Value && !desktopLook.ReduceMotion,
		}
		if desktopLook.ReduceMotion {
			spec.unavailable = "Reduce motion is on in Ryoku Settings, so it applies here too"
		}
		dims, event := switchRow(gtx, th, &s.rows[rowMotion], &s.motion, spec)
		if event.changed || event.resetToggle {
			previous := a.reducedMotion.Value
			next := event.on && !event.resetToggle
			if next != previous && a.saveReducedMotion(next) {
				a.notify(gtx.Now, "Reduce motion turned "+onOff(next), func() { a.saveReducedMotion(previous) })
			}
		}
		return dims
	}
	return settingsSection(gtx, th, "Appearance", index, total,
		func(gtx layout.Context) layout.Dimensions {
			row := &s.rows[rowStyle]
			row.Title, row.First, row.NoReset = "Style", true, true
			row.Detail = "Design, colours, light or dark and contrast follow Ryoku Settings as you change them"
			row.Unavailable = ""
			if !styleSettingsAvailable() {
				row.Unavailable = "Ryoku Settings is not available on this system"
			}
			s.openStyle.Label, s.openStyle.Kind, s.openStyle.Small = "Open Style settings", kit.PlaqueLine, true
			// a press on a plaque that cannot act is still read, so it is not
			// held over until the plaque can
			if pressed := s.openStyle.Clicked(gtx); pressed && row.Unavailable == "" {
				if err := startDetached("ryoku-shell", "hub", "open", "style"); err != nil {
					a.status, a.statusBad = "Could not open Ryoku Settings: "+err.Error()+". Open it from the launcher, then choose Style.", true
				}
			}
			return row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.openStyle.Layout(gtx, th) })
		},
		func(gtx layout.Context) layout.Dimensions {
			row := &s.rows[rowStyleInUse]
			row.Title, row.Detail, row.NoReset = "In use now", styleSummary(desktopLook), true
			return row.Layout(gtx, th, nil)
		},
		motionRow,
	)
}

// styleSummary reads the look back as one line, so the page shows what the
// window is wearing and changes with it.
func styleSummary(d lithicpalette.Desktop) string {
	name := d.Design.String()
	parts := []string{
		strings.ToUpper(name[:1]) + name[1:],
		choose(d.Colours == lithicpalette.Wallpaper, "Wallpaper colours", "Ryoku colours"),
		choose(d.Palette.Dark, "Dark", "Light"),
		choose(d.Look.Contrast == lithicpalette.High, "High contrast", "Standard contrast"),
	}
	// tint only exists in Lithic, and only on the wallpaper's colours
	if d.Design == design.Lithic && d.Colours == lithicpalette.Wallpaper {
		switch d.Look.Tint {
		case lithicpalette.TintLow:
			parts = append(parts, "Tint low")
		case lithicpalette.TintMedium:
			parts = append(parts, "Tint medium")
		default:
			parts = append(parts, "No tint")
		}
	}
	return strings.Join(parts, "  ·  ")
}

// -- 02 Software sources --

func (a *App) settingsSources(gtx layout.Context, th *theme.Theme, index, total int) layout.Dimensions {
	s := &a.settings
	choices := a.sourceChoices()
	// source lays out one source's switch and saves the change at once.
	source := func(row int, toggle *kit.Toggle, spec switchSpec, name string, set func(*state.SourceChoices, bool), current bool, first bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			spec.on, spec.first, spec.modified = current, first, !current
			dims, event := switchRow(gtx, th, &s.rows[row], toggle, spec)
			if event.changed || event.resetToggle {
				next := event.on || event.resetToggle
				updated := a.sourceChoices()
				set(&updated, next)
				if next != current && a.saveSourceChoices(updated) {
					// Undo puts back this one source, not the whole set, so it
					// stays right however many changes were made after it
					a.notify(gtx.Now, name+" turned "+onOff(next), func() {
						restored := a.sourceChoices()
						set(&restored, current)
						a.saveSourceChoices(restored)
					})
				}
			}
			return dims
		}
	}
	rows := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			row := &s.rows[rowSourcesNote]
			row.Title, row.Detail, row.NoReset, row.First = "Hidden sources stay installed", "Turn a source back on here at any time", true, true
			return row.Layout(gtx, th, nil)
		},
		source(rowCustomisations, &s.customisations,
			switchSpec{title: "Customisation", detail: "Subshells, bars, Fastfetch and desktop components"},
			"Customisation", func(c *state.SourceChoices, on bool) { c.Customisations = on }, choices.Customisations, false),
		source(rowApps, &s.apps,
			switchSpec{title: "Ryoku apps", detail: "Official Hyperion applications, which need Nix to install"},
			"Ryoku apps", func(c *state.SourceChoices, on bool) { c.Apps = on }, choices.Apps, false),
		source(rowNix, &s.nix,
			switchSpec{title: "Nixpkgs", detail: "Browse and install packages from Nixpkgs"},
			"Nixpkgs", func(c *state.SourceChoices, on bool) { c.Nix = on }, choices.Nix, false),
		source(rowFlatpak, &s.flatpak,
			switchSpec{title: "Flatpak", detail: "Browse and install applications from Flathub"},
			"Flatpak", func(c *state.SourceChoices, on bool) { c.Flatpak = on }, choices.Flatpak, false),
	}
	if (choices.Apps || choices.Nix) && !a.nixReady(gtx.Now) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			row := &s.rows[rowNixMissing]
			row.Title, row.Detail, row.NoReset = "Nix is not installed", "Run the copied command in a terminal to enable Nix installations", true
			s.nixCopy.Label, s.nixCopy.Kind, s.nixCopy.Small = "Copy install command", kit.PlaqueLine, true
			if s.nixCopy.Clicked(gtx) {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(hostNixInstallCommand()))})
				a.notify(gtx.Now, "Nix install command copied", nil)
			}
			return row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.nixCopy.Layout(gtx, th) })
		})
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		row := &s.rows[rowSetup]
		row.Title, row.Detail, row.NoReset = "Guided setup", "Go through these choices again, one question at a time", true
		s.setup.Label, s.setup.Kind, s.setup.Small = "Run setup", kit.PlaqueLine, true
		if s.setup.Clicked(gtx) {
			a.loadSetupChoices()
			a.welcome = true
			a.view = viewWelcome
			a.welcomeStep = 0
		}
		return row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.setup.Layout(gtx, th) })
	})
	return settingsSection(gtx, th, "Software sources", index, total, rows...)
}

// -- 03 Installing --

func (a *App) settingsInstalling(gtx layout.Context, th *theme.Theme, index, total int) layout.Dimensions {
	s := &a.settings
	return settingsSection(gtx, th, "Installing", index, total, func(gtx layout.Context) layout.Dimensions {
		kinds := a.methodChoices()
		saved := a.state.Data.PreferredProvider
		selected := 0
		for i, kind := range kinds {
			if kind == saved {
				selected = i
			}
		}
		labels := make([]string, len(kinds))
		for i, kind := range kinds {
			labels[i] = methodName(kind)
		}
		row := &s.rows[rowMethod]
		row.Title, row.First, row.Activatable = "Preferred method", true, false
		row.Changed = saved != ""
		row.Detail = strings.TrimSuffix(methodDescription(kinds[selected]), ".")
		row.Unavailable = ""
		if saved != "" && kinds[selected] != saved {
			row.Detail = "Your saved choice, " + methodName(saved) + ", is not available on this system, so each application uses a recommended source"
		}
		if len(kinds) == 1 {
			row.Unavailable = "No other installation method is available on this system"
		}
		// three long names do not fit beside the text: they take the row's width
		row.Stacked = len(kinds) > 2
		s.method.Labels, s.method.Selected = labels, selected
		for row.Reset.Clicked(gtx) {
			previous := saved
			if a.savePreferredMethod("") {
				a.notify(gtx.Now, "Preferred method set to Automatic", func() { a.savePreferredMethod(previous) })
			}
		}
		dims := row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.method.Layout(gtx, th) })
		if chosen, ok := s.method.Changed(); ok && chosen < len(kinds) && kinds[chosen] != saved {
			previous := saved
			if a.savePreferredMethod(kinds[chosen]) {
				a.notify(gtx.Now, "Preferred method set to "+methodName(kinds[chosen]), func() { a.savePreferredMethod(previous) })
			}
		}
		return dims
	})
}

// -- Updates --

// pollUpdates collects the result of an update check and keeps the status
// message fresh while the page is open. It reports whether updates exist at all
// in this build.
func (a *App) pollUpdates(gtx layout.Context) bool {
	available := updater.Available()
	if a.updateDone == nil {
		a.updateDone = make(chan error, 1)
	}
	select {
	case err := <-a.updateDone:
		a.updateBusy = false
		a.updateError = ""
		a.updateReadAt = time.Time{}
		if err != nil {
			a.updateError = err.Error()
		}
	default:
	}
	if !gtx.Now.Before(a.updateReadAt) {
		a.updateReadAt = gtx.Now.Add(time.Second)
		a.updateMessage = updater.Message()
	}
	if available {
		gtx.Execute(op.InvalidateCmd{At: a.updateReadAt})
	}
	return available
}

func (a *App) startUpdateCheck() {
	a.updateBusy = true
	a.updateError = ""
	a.updateMessage = "Checking GitHub for tested updates…"
	done := a.updateDone
	go func() {
		done <- updater.CheckNow()
		if a.win != nil {
			a.win.Invalidate()
		}
	}()
}

func (a *App) settingsUpdates(gtx layout.Context, th *theme.Theme, index, total int, available bool) layout.Dimensions {
	s := &a.settings
	return settingsSection(gtx, th, "Updates", index, total,
		func(gtx layout.Context) layout.Dimensions {
			enabled := updater.Automatic()
			spec := switchSpec{title: "Automatic updates", detail: a.updateMessage, on: enabled, first: true}
			if !available {
				spec.unavailable = updater.Message()
			}
			row := &s.rows[rowUpdates]
			row.NoReset = true
			dims, event := switchRow(gtx, th, row, &s.updates, spec)
			if event.changed && available {
				if err := updater.SetAutomatic(event.on); err != nil {
					a.updateError = err.Error()
				} else {
					a.updateError = ""
					a.notify(gtx.Now, "Automatic updates turned "+onOff(event.on), func() { _ = updater.SetAutomatic(!event.on) })
				}
			}
			return dims
		},
		func(gtx layout.Context) layout.Dimensions {
			row := &s.rows[rowCheck]
			row.Title, row.NoReset = "Check for updates", true
			row.Unavailable = ""
			revision := updater.Revision()
			if len(revision) > 8 {
				revision = revision[:8]
			}
			detail := "Current build " + revision
			if checked := updater.LastChecked(); !checked.IsZero() && !a.updateBusy {
				detail += "  ·  Last checked " + checked.Local().Format("2 Jan 2006 15:04")
			}
			row.Detail = detail
			switch {
			case a.updateError != "":
				row.Detail = a.updateError + ". Check the connection, then try again"
			case a.updateBusy:
				row.Detail = "Checking GitHub for tested updates"
			}
			if !available {
				row.Unavailable = "Updates are managed by your package manager in this build"
			}
			s.check.Label, s.check.Kind, s.check.Small = choose(a.updateBusy, "Checking", "Check now"), kit.PlaqueLine, true
			s.check.Busy = a.updateBusy
			if pressed := s.check.Clicked(gtx); pressed && available {
				a.startUpdateCheck()
				gtx.Execute(op.InvalidateCmd{})
			}
			return row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.check.Layout(gtx, th) })
		},
	)
}
