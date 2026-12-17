package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/legacy"
	"github.com/Ryoku-dev/ryostore-app/internal/metadata"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/platform"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/spots"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/Ryoku-dev/ryostore-app/internal/team"
	"github.com/Ryoku-dev/ryostore-app/internal/updater"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

const (
	viewDiscover    = "discover"
	viewWelcome     = "welcome"
	viewPreferences = "preferences"
	viewBrowse      = "browse"
	viewInstalled   = "installed"
	viewUpdates     = "updates"
)

type scanResult struct {
	installed []service.Installed
	updates   []service.Update
	checked   bool // whether it looked for updates
}

type metadataResult struct {
	appID string
	data  metadata.FlathubApp
	err   error
}

type catalogResult struct {
	source string
	total  int
	err    error
}

type App struct {
	settings      settingsPage
	counts        installCountState
	pendingLook   atomic.Pointer[lithicpalette.Desktop]
	updateBusy    bool
	updateDone    chan error
	updateMessage string
	updateError   string
	updateReadAt  time.Time

	nixCheckAt                               time.Time
	nixCopy                                  kit.Plaque
	desktopInstallButton                     kit.Plaque
	desktopRemoveButton                      kit.Plaque
	jobs                                     []*job
	jobCh                                    chan jobResult
	team                                     team.List // under mu
	asked                                    question
	asking                                   kit.Confirm
	seenAt                                   map[string]time.Time
	smallOrder                               []string
	galleryList                              layout.List
	openFolder                               string
	entryCounts                              map[string]int
	wholeEntries                             map[string]desktopcatalog.Entry
	narrow, narrowRail                       bool
	treeDismiss                              kit.Click
	countedEntries                           []desktopcatalog.Entry
	navGroupMotion                           map[string]*anim.Tween
	promoDeadline                            time.Time
	promoPaused                              bool
	promoPause                               kit.Click
	setupYes, setupNo                        kit.Plaque
	setupDownload                            bool
	bootstrapBusy                            bool
	bootstrapResult                          chan error
	promoGroup                               string
	promoIndex, promoFrom                    int
	promoStart                               time.Time
	promoPrev, promoNext                     kit.Click
	promoOpen                                kit.Plaque
	promoDots                                map[int]*kit.Click
	promoDotMorph                            map[int]*anim.Tween
	desktopReceipts                          []desktopcatalog.Receipt
	receiptProblems                          []string
	receiptRefresh                           kit.Plaque
	installedDesktopFilter                   string
	installedDesktopReverse                  bool
	installedTabSelection                    tabSelection
	installedTabMotion                       time.Time
	sheetFolio                               kit.Folio
	collapseAllBtn                           kit.Click
	compactSearchBtn                         kit.Click
	navHoverLean                             map[string]*anim.Tween
	navSelection                             railSelection
	desktopEntries                           []desktopcatalog.Entry
	desktopRefresh                           chan []desktopcatalog.Entry
	desktopSynced                            bool
	desktopSelected                          string
	creatorSelected                          string
	creatorFilter                            string
	creatorShown                             int
	creatorName                              string
	creatorList                              layout.List
	desktopList                              layout.List
	desktopDetailList                        layout.List
	detailMotionStart                        time.Time
	cardHoverMotion                          map[string]*anim.Tween
	cardPlanes                               map[string]*kit.PressPlane
	desktopPlaques                           map[string]*kit.Plaque
	chipRows                                 map[string]*chipRow
	methodMotion                             map[string]*anim.Tween
	sidebarWidthMotion                       anim.Tween
	searchList                               layout.List
	searchOpen                               [3]bool
	found                                    searchResult
	foundFor                                 string
	sourcePopoverMotion                      time.Time
	appDetailMotionStart                     time.Time
	galleryFrom                              int
	galleryDir                               int
	galleryMotionStart                       time.Time
	galleryThumbButtons                      map[string]*kit.Click
	sheetRuler                               kit.TickRuler
	pageMaker, pageOrigin                    string
	originPicker                             kit.Picker
	pageOrder                                itemOrder
	makerPicker, orderPicker, categoryPicker kit.Picker
	// menuOpen is whether the last frame drew an open menu
	menuOpen bool
	// searchAsked waits for the search field to be drawn, to focus it
	searchAsked                                    bool
	installedKind                                  kit.Segmented
	arranged                                       []desktopcatalog.Entry
	arrangedMakers, arrangedOrigins                []string
	arrangedKey                                    string
	desktopButtons                                 map[string]*kit.Click
	desktopBack                                    kit.Plaque
	setupCustom, setupApps, setupNix, setupFlatpak widget.Bool
	softwareStarted                                map[model.ProviderKind]bool

	skipWelcome        kit.Click
	welcomeContinue    kit.Click
	welcomeBack        kit.Plaque
	welcomeStep        int
	showConfig         bool
	managementButtons  map[string]*kit.Plaque
	managementRefresh  kit.Plaque
	launchErrors       chan error
	sourceDismiss      kit.Click
	sourceSurface      kit.Click
	navigationExpanded bool
	navigationList     layout.List
	win                *app.Window
	theme              *material.Theme
	catalog            *catalog.Catalog
	service            *service.Service
	state              *state.Store
	host               platform.Info
	selected           model.Distro

	view              string
	category          string
	source            string
	selectedID        string
	lastQuery         string
	query             kit.Search
	advanced          kit.Toggle
	preferencesButton kit.Click
	collapseButton    kit.Click
	searchButton      kit.Click
	filtersButton     kit.Plaque
	welcomeButton     kit.Click
	sourcesOpen       bool
	collapsed         bool
	welcome           bool
	reducedMotion     widget.Bool
	galleryPrevious   kit.Click
	galleryNext       kit.Click
	galleryIndex      int
	galleryCount      int
	motionStart       time.Time
	motionFrom        string
	storefrontList    layout.List
	list              layout.List
	detailList        layout.List

	navButtons        map[string]*kit.Click
	sourceButtons     map[string]*kit.Click
	cardButtons       map[string]*kit.Click
	providerButtons   map[string]*kit.Click
	backButton        kit.Plaque
	actionButton      kit.Plaque
	refreshButton     kit.Click
	heroPrimaryButton kit.Click
	heroDetailsButton kit.Click

	variantSelection     map[string]int
	checking             map[string]bool
	metadata             map[string]metadata.FlathubApp
	metadataLoading      map[string]bool
	metadataFailedAt     map[string]time.Time
	images               map[string]paint.ImageOp
	screenshots          map[string]map[int]paint.ImageOp
	imageLoading         map[string]bool
	imageFailedAt        map[string]time.Time
	installed            []service.Installed
	installedApps        []model.Application
	updates              []service.Update
	updateApps           []model.Application
	scanBusy             bool
	scanUpdatesRequested bool
	scanAgain            bool
	status               string
	statusBad            bool
	catalogLoading       bool
	catalogPending       int
	catalogTotal         int
	catalogEpoch         uint64
	discoverCacheKey     string
	discoverApps         []model.Application
	discoverCats         []string
	discoverCount        int
	sourceCounts         map[string]int
	spots                spots.Board // under mu
	spotsAsked           time.Time
	installedIDs         map[string]struct{}

	scanCh     chan scanResult
	metadataCh chan metadataResult
	imageCh    chan imageResult
	catalogCh  chan catalogResult
	mu         sync.RWMutex
}

// WindowAppID is the toplevel app id of the Ryostore window: the class Ryoku's
// Hyprland and niri window rules open maximized, and the StartupWMClass of
// the desktop entry. The plain "ryostore" class belongs to the install
// terminal and floats.
const WindowAppID = "dev.ryoku.ryostore"

func Run() error {
	// what an older build saved under the name ryomarket comes along first
	legacy.Migrate()
	c, err := catalog.Load()
	if err != nil {
		return err
	}
	if cachedApps, _, ok := catalog.LoadFlathubCache(); ok {
		c.Merge(cachedApps)
	}
	nixCacheLoaded := false
	if cachedApps, ok := catalog.LoadNixCache(); ok {
		c.Merge(cachedApps)
		nixCacheLoaded = true
	}
	st, err := state.Open()
	if err != nil {
		return err
	}
	host := platform.Detect()
	catalog.DiscoverNix()
	if host.Distro == model.DistroNixOS && !nixCacheLoaded {
		if cachedApps, ok := catalog.LoadLegacyNixOSCache(); ok {
			c.Merge(cachedApps)
		}
	}
	selected := host.Distro
	if selected == model.DistroUnknown {
		selected = model.DistroGeneric
	}
	host.Distro = selected
	desktopEntries, err := desktopcatalog.Load()
	if err != nil {
		return err
	}

	// The toplevel app id is what compositor rules, the dock and the desktop
	// entry match on, so it is fixed here rather than taken from the binary's
	// name, and read when the window is created below.
	app.ID = WindowAppID
	win := new(app.Window)
	win.Option(
		app.Title("Ryostore"),
		app.Size(unit.Dp(1280), unit.Dp(820)),
		app.MinSize(unit.Dp(760), unit.Dp(600)),
	)

	cachedTotal, providerCounts := c.ProviderCounts()

	a := &App{
		win:               win,
		theme:             newTheme(),
		catalog:           c,
		service:           service.New(c),
		state:             st,
		host:              host,
		selected:          selected,
		view:              viewDiscover,
		category:          "All",
		source:            sourceAll,
		list:              layout.List{Axis: layout.Vertical},
		detailList:        layout.List{Axis: layout.Vertical},
		navButtons:        map[string]*kit.Click{},
		sourceButtons:     map[string]*kit.Click{},
		cardButtons:       map[string]*kit.Click{},
		providerButtons:   map[string]*kit.Click{},
		variantSelection:  map[string]int{},
		checking:          map[string]bool{},
		metadata:          map[string]metadata.FlathubApp{},
		metadataLoading:   map[string]bool{},
		metadataFailedAt:  map[string]time.Time{},
		images:            map[string]paint.ImageOp{},
		screenshots:       map[string]map[int]paint.ImageOp{},
		imageLoading:      map[string]bool{},
		imageFailedAt:     map[string]time.Time{},
		desktopEntries:    desktopEntries,
		desktopList:       layout.List{Axis: layout.Vertical},
		creatorList:       layout.List{Axis: layout.Vertical},
		desktopDetailList: layout.List{Axis: layout.Vertical},
		desktopButtons:    map[string]*kit.Click{},
		softwareStarted:   map[model.ProviderKind]bool{},
		catalogTotal:      cachedTotal,
		sourceCounts:      buildSourceCounts(cachedTotal, providerCounts),
		installedIDs:      map[string]struct{}{},
		scanCh:            make(chan scanResult, 2),
		metadataCh:        make(chan metadataResult, 4),
		imageCh:           make(chan imageResult, 4),
		catalogCh:         make(chan catalogResult, 4),
	}
	a.reducedMotion.Value = st.Data.Appearance.ReducedMotion
	a.welcome = st.Data.Sources == nil
	a.loadSetupChoices()
	a.bootstrapResult = make(chan error, 1)
	a.desktopReceipts, a.receiptProblems = desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	if a.welcome {
		a.view = viewWelcome
	} else {
		a.view = a.landingView()
	}
	a.managementButtons = map[string]*kit.Plaque{}
	a.launchErrors = make(chan error, 4)
	a.storefrontList.Axis = layout.Vertical
	a.theme = newTheme()
	a.refreshCatalogStats()
	a.query.SingleLine = true
	for _, key := range []string{viewDiscover, viewBrowse, viewInstalled, viewUpdates} {
		a.navButtons[key] = new(kit.Click)
	}
	if selected != model.DistroUnknown {
		a.startScan(false)
	}
	if !a.welcome {
		a.startCatalogRefresh()
	}
	a.loadTeam()
	go trimPictures(filepath.Dir(imageCachePath("")), keptPictures)
	go a.watchTheme(context.Background())

	go func() {
		err := a.loop()
		a.finishChanges()
		updater.Stop()
		if err != nil {
			log.Printf("Ryostore: %v", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
	return nil
}

func (a *App) loop() error {
	defer a.counts.stop()
	var ops op.Ops
	for {
		switch e := a.win.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ConfigEvent:
			kit.SetFocused(e.Config.Focused)
		case app.FrameEvent:
			a.consumeAsync()
			gtx := app.NewContext(&ops, e)
			a.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (a *App) consumeAsync() {
	a.counts.receive()
	select {
	case entries := <-a.desktopRefresh:
		a.desktopRefresh = nil
		if len(entries) > 0 && a.sourceChoices().Customisations {
			a.desktopEntries = entries
			a.desktopSynced = true
			a.catalogEpoch++
			a.invalidateDiscoverCache()
		}
	default:
	}
	a.consumeJobs()
	select {
	case err := <-a.bootstrapResult:
		a.bootstrapBusy = false
		a.nixCheckAt = time.Now().Add(5 * time.Second)
		if err != nil {
			a.status, a.statusBad = err.Error(), true
		} else {
			a.setupNix.Value = true
			a.setupApps.Value = true
			a.finishSetup()
		}
	default:
	}

	for {
		select {
		case err := <-a.launchErrors:
			a.status, a.statusBad = err.Error(), true
		default:
			goto metadata
		}
	}
metadata:
	for {
		select {
		case result := <-a.metadataCh:
			a.mu.Lock()
			delete(a.metadataLoading, result.appID)
			if result.err == nil {
				a.metadata[result.appID] = result.data
				delete(a.metadataFailedAt, result.appID)
			} else {
				a.metadataFailedAt[result.appID] = time.Now()
			}
			a.mu.Unlock()
		default:
			goto images
		}
	}
images:
	for {
		select {
		case result := <-a.imageCh:
			key := imageAssetKey(result.appID, result.asset, result.index)
			a.mu.Lock()
			delete(a.imageLoading, key)
			if result.ok {
				if result.asset == "icon" {
					a.images[result.appID] = result.op
				} else {
					if a.screenshots[result.appID] == nil {
						a.screenshots[result.appID] = map[int]paint.ImageOp{}
					}
					a.screenshots[result.appID][result.index] = result.op
					a.keepSmall(result.appID)
				}
				delete(a.imageFailedAt, key)
			} else {
				a.imageFailedAt[key] = time.Now()
			}
			a.mu.Unlock()
		default:
			goto scans
		}
	}
scans:
	for {
		select {
		case result := <-a.scanCh:
			a.installed = result.installed
			a.installedApps = uniqueApplicationsFromInstalled(result.installed)
			if result.checked {
				a.updates = result.updates
				a.updateApps = uniqueApplicationsFromUpdates(result.updates)
			}
			a.refreshVisibleInstalledIDs()
			a.scanBusy = false
			if a.scanAgain {
				check := a.scanUpdatesRequested || result.checked
				a.scanAgain, a.scanUpdatesRequested = false, false
				a.startScan(check)
			}
		default:
			goto catalogue
		}
	}
catalogue:
	for {
		select {
		case result := <-a.catalogCh:
			if a.catalogPending > 0 {
				a.catalogPending--
			}
			a.catalogLoading = a.catalogPending > 0
			hidden := (result.source == "Flathub" && !a.sourceChoices().Flatpak) || (result.source == "Nixpkgs" && !a.sourceChoices().Nix)
			if result.err != nil {
				if result.source == "Flathub" {
					delete(a.softwareStarted, model.ProviderFlatpak)
				} else if result.source == "Nixpkgs" {
					delete(a.softwareStarted, model.ProviderNixProfile)
				}
				if !hidden {
					a.status = result.source + " is not answering right now; it will be tried again when you open Software. (" + shortError(result.err) + ")"
					a.statusBad = true
				}
				continue
			}
			a.catalogEpoch++
			a.invalidateDiscoverCache()
			a.refreshCatalogStats()
			if !hidden && (strings.Contains(result.source, "repositories") || result.source == "Nixpkgs") {
				a.status = fmt.Sprintf("%s synced · %d packages", result.source, result.total)
				a.statusBad = false
			}
			if a.host.Distro != model.DistroUnknown && !a.scanBusy {
				a.startScan(a.view == viewUpdates)
			}
		default:
			return
		}
	}
}

// refreshTheme applies a look the watcher found. It runs on the window's
// goroutine, so the shared theme and the palette are only ever replaced here.
func (a *App) refreshTheme() {
	if d := a.pendingLook.Swap(nil); d != nil {
		applyDesktop(*d)
		a.theme = newTheme()
	}
}

// railWidth is the sidebar with room for icons only.
const railWidth = 68

func (a *App) layout(gtx layout.Context) layout.Dimensions {
	a.refreshTheme()
	a.syncMotion()
	a.shortcuts(gtx)
	a.menuOpen = false
	fill(gtx, colors.rail)
	if a.view == viewWelcome {
		fill(gtx, colors.bg)
		return a.onboarding(gtx)
	}
	a.narrow = gtx.Constraints.Max.X < gtx.Dp(900)
	open := !a.collapsed && (!a.narrow || a.navigationExpanded)
	a.searchAsked = a.searchAsked && open
	a.followSearch()
	targetWidth := choose[float32](open, 268, railWidth)
	a.sidebarWidthMotion.Duration = took(260*time.Millisecond, sharedTheme.Spec().Motion.Spatial)
	a.sidebarWidthMotion.Ease = ease
	a.sidebarWidthMotion.Set(gtx, targetWidth)
	currentWidth := targetWidth
	if !a.motionReduced() {
		currentWidth = a.sidebarWidthMotion.Value(gtx)
	}
	// a narrow window keeps its page and lays the tree over it, but someone
	// searching has to see both
	laid := a.narrow && !a.searching()
	over := laid && currentWidth > railWidth
	dims := layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(layout.Spacer{Width: unit.Dp(choose(laid, railWidth, currentWidth))}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gap := unit.Dp(8)
			if !engraved() {
				gap = unit.Dp(sharedTheme.Spec().Size.PaneGap)
			}
			return layout.Inset{Top: gap, Right: gap, Bottom: gap}.Layout(gtx, a.framedSheet)
		}),
	)
	if over {
		if a.treeDismiss.Clicked(gtx) {
			a.navigationExpanded = false
		}
		a.treeDismiss.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp("Close the sidebar").Add(gtx.Ops)
			scrim := withAlpha(colors.rail, uint8(150*(currentWidth-railWidth)/(268-railWidth)))
			fill(gtx, scrim)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
	func(gtx layout.Context) {
		size := image.Pt(gtx.Dp(unit.Dp(currentWidth)), gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(size)
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		a.navigation(gtx, currentWidth < 140)
		if over {
			paint.FillShape(gtx.Ops, colors.line, clip.Rect(image.Rect(size.X-max(1, gtx.Dp(1)), 0, size.X, size.Y)).Op())
		}
	}(gtx)
	a.noticeLayer(gtx)
	a.questionLayer(gtx)
	a.pollInstallCounts(gtx)
	return dims
}

func (a *App) framedSheet(gtx layout.Context) layout.Dimensions {
	if !a.viewEnabled(a.view) {
		a.navigate(a.landingView())
	}
	return kit.Pane{Kind: kit.PanePage}.Layout(gtx, sharedTheme, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		if engraved() {
			topCut := gtx.Dp(sharedTheme.Cut.Large)
			footCut := gtx.Dp(sharedTheme.Cut.Mid)
			defer clip.Outline{Path: kit.Shape(gtx, sharedTheme, image.Rectangle{Max: size}, topCut, topCut, footCut, footCut)}.Op().Push(gtx.Ops).Pop()
			a.engraveSheet(gtx, size)
		} else {
			defer partClip(gtx, image.Rectangle{Max: size}, sharedTheme.Spec().Corner.Pane).Push(gtx.Ops).Pop()
		}

		inset := unit.Dp(28)
		if size.X < gtx.Dp(unit.Dp(800)) {
			inset = 18
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 20, Left: inset, Right: inset, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.navigationMotion(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(a.breadcrumb),
							layout.Flexed(1, a.body),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: inset, Right: inset}.Layout(gtx, a.jobStrip)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !a.catalogLoading && !a.scanBusy && !(a.statusBad && a.status != "") {
					return layout.Dimensions{}
				}
				status, colour := a.footerStatus()
				return layout.Inset{Left: inset, Right: inset, Bottom: 6}.Layout(gtx, label(a.theme, 12, status, colour).Layout)
			}),
		)
	})
}

// engraveSheet prints Lithic's registration marks and the page's folio numeral
// behind a page that is at its top.
func (a *App) engraveSheet(gtx layout.Context, size image.Point) {
	kit.RegistrationSheet(gtx, sharedTheme)
	meta := a.currentSheetMeta()
	if meta.number == "" || a.sheetScrollProgress() >= 0 {
		return
	}
	folioW := max(0, size.X-gtx.Dp(48))
	folioH := min(gtx.Dp(200), max(0, size.Y-gtx.Dp(80)))
	if folioW <= 0 || folioH <= 0 {
		return
	}
	defer op.Offset(image.Pt(max(0, size.X-folioW-gtx.Dp(22)), max(0, size.Y-folioH-gtx.Dp(32)))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(folioW, folioH))
	a.sheetFolio.Layout(gtx, sharedTheme, meta.number, meta.gloss)
}

func (a *App) ensureDiscoverCache() {
	key := fmt.Sprintf("%d\x00%s\x00%s\x00%s", a.catalogEpoch, a.source, a.category, fmt.Sprint(a.advanced.Value)+a.view)
	if key == a.discoverCacheKey {
		return
	}
	providers := sourceKinds(a.source)
	if a.source == sourceAll {
		providers = a.browseProviders()
	}
	curated := a.view != viewBrowse && a.source == sourceAll && a.category == "All"
	result := catalog.BrowseResult{Categories: []string{"All"}}
	if a.source != "nix-flake" && a.sourceEnabled(a.source) {
		result = a.catalog.BrowseFilteredFor(a.selected, "", a.category, providers, curated, func(item model.Application) bool {
			return item.Ecosystem == nil && a.softwareVisible(item)
		})
	}
	a.discoverCacheKey = key
	a.discoverApps = result.Apps
	if a.sourceChoices().Apps && (a.source == sourceAll || a.source == "nix-flake") {
		var official []model.Application
		if a.category == "All" || a.category == "Ryoku" || a.category == "" {
			official = a.officialShowcaseApps()
		}
		a.discoverApps = append(official, a.discoverApps...)
		result.Count += len(official)
		if a.source == sourceAll && !slices.Contains(result.Categories, "Ryoku") {
			result.Categories = append(result.Categories, "Ryoku")
		}
	}
	a.discoverCats = result.Categories
	a.discoverCount = result.Count
}

func (a *App) invalidateDiscoverCache() {
	a.discoverCacheKey, a.foundFor, a.arrangedKey = "", "", ""
}

func (a *App) body(gtx layout.Context) layout.Dimensions {
	if !a.viewEnabled(a.view) {
		a.navigate(a.landingView())
	}
	if a.searching() {
		return a.searchPage(gtx)
	}
	if a.desktopSelected != "" && a.sourceChoices().Customisations {
		for _, e := range a.desktopEntries {
			if e.ID() == a.desktopSelected {
				return a.desktopDetail(gtx, e)
			}
		}
		a.desktopSelected = ""
	}
	if a.selectedID != "" {
		if item, ok := a.catalog.App(a.selectedID); ok && a.softwareVisible(item) {
			return a.detail(gtx, item)
		}
		a.selectedID = ""
	}
	if a.view == "desktop:installed" {
		return a.desktopInstalled(gtx)
	}
	if isDesktopView(a.view) {
		return a.desktopPage(gtx)
	}
	switch a.view {
	case viewCreators:
		return a.creatorPage(gtx)
	case viewDevApps:
		return a.devAppsPage(gtx)
	case viewDownloads:
		return a.downloadsPage(gtx)
	case viewPreferences:
		return a.settingsView(gtx)
	case viewInstalled:
		return a.installedView(gtx)
	case viewUpdates:
		return a.updatesView(gtx)
	case viewBrowse:
		if !a.softwareEnabled() {
			return layout.Dimensions{}
		}
		return a.browse(gtx)
	default:
		return a.editorialStorefront(gtx)
	}
}

func (a *App) appGrid(gtx layout.Context, apps []model.Application) layout.Dimensions {
	cols := tileColumns(gtx)
	return a.scrollList(gtx, &a.list, (len(apps)+cols-1)/cols, func(gtx layout.Context, row int) layout.Dimensions {
		return cellRow(gtx, cols, row*cols, len(apps), func(gtx layout.Context, i int) layout.Dimensions {
			return a.staggerReveal(gtx, a.motionStart, i, 0, 14, 260*time.Millisecond, 26*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
				return a.appCard(gtx, apps[i])
			})
		})
	})
}

var iconInbox = kit.Icon(symbols.Inbox)

func initials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "?"
	}
	runes := []rune(parts[0])
	if len(parts) == 1 {
		if len(runes) >= 2 {
			return strings.ToUpper(string(runes[:2]))
		}
		return strings.ToUpper(string(runes))
	}
	second := []rune(parts[1])
	if len(runes) == 0 || len(second) == 0 {
		return strings.ToUpper(string([]rune(name)[0]))
	}
	return strings.ToUpper(string([]rune{runes[0], second[0]}))
}

func (a *App) appInstalled(appID string) bool {
	_, ok := a.installedIDs[appID]
	return ok
}

func (a *App) detail(gtx layout.Context, item model.Application) layout.Dimensions {
	return a.applicationDetail(gtx, item)
}

func (a *App) nixConfigGuide(gtx layout.Context, variant model.Variant) layout.Dimensions {
	pkg := strings.TrimSpace(variant.Package)
	if pkg == "" {
		pkg = "package-name"
	}
	snippet := "environment.systemPackages = with pkgs; [\n  " + pkg + "\n];"
	if variant.FlakeRef != "" {
		snippet = "environment.systemPackages = [\n  (builtins.getFlake " + strconv.Quote(variant.FlakeRef) + ").packages.${pkgs.stdenv.hostPlatform.system}." + pkg + "\n];"
	}
	return boxed(gtx, colors.surface2, colors.line, unit.Dp(14), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(mediumLabel(a.theme, unit.Sp(10), caps("Add to your NixOS config"), colors.bright).Layout),
			layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			layout.Rigid(label(a.theme, unit.Sp(10), "Put this in whichever module owns your system packages:", colors.subtle).Layout),
			layout.Rigid(layout.Spacer{Height: unit.Dp(9)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return codeBox(gtx, 12, func(gtx layout.Context) layout.Dimensions {
					l := label(a.theme, unit.Sp(11), snippet, colors.bright)
					l.Font.Typeface = font.Typeface("SpaceMono Nerd Font, monospace")
					return l.Layout(gtx)
				})
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(label(a.theme, unit.Sp(10), "Then rebuild with your usual nixos-rebuild or flake command.", colors.dim).Layout),
		)
	})
}

func (a *App) hasUpdate(appID string, variantIndex int) bool {
	for _, item := range a.updates {
		if item.App.ID == appID && item.VariantIndex == variantIndex {
			return true
		}
	}
	return false
}

func (a *App) preferredVariant(item model.Application) int {
	if a.view == viewUpdates {
		for _, update := range a.updates {
			if update.App.ID == item.ID && a.installedSourceEnabled(update.Installed) {
				return update.VariantIndex
			}
		}
	}
	if a.view == viewInstalled {
		for _, installed := range a.installed {
			if installed.App.ID == item.ID && a.installedSourceEnabled(installed) {
				return installed.VariantIndex
			}
		}
	}
	if selected, ok := a.variantSelection[item.ID]; ok && selected >= 0 && selected < len(item.Variants[a.selected]) && a.variantEnabled(item.Variants[a.selected][selected]) {
		return selected
	}
	return a.defaultVariant(item)
}

func (a *App) defaultVariant(item model.Application) int {
	variants := item.Variants[a.selected]
	if kinds := sourceKinds(a.source); len(kinds) == 1 {
		for i, variant := range variants {
			if variant.Kind == kinds[0] && a.variantEnabled(variant) {
				return i
			}
		}
	}
	if a.state != nil && a.state.Data.PreferredProvider != "" {
		for i, variant := range variants {
			if variant.Kind == a.state.Data.PreferredProvider && a.methodAvailable(variant) {
				return i
			}
		}
	}
	recommended := item.RecommendedVariant(a.selected)
	if recommended >= 0 && recommended < len(variants) && a.methodAvailable(variants[recommended]) {
		return recommended
	}
	for i, variant := range variants {
		if a.methodAvailable(variant) {
			return i
		}
	}
	if recommended >= 0 && recommended < len(variants) && a.variantEnabled(variants[recommended]) {
		return recommended
	}
	return -1
}

func (a *App) installedView(gtx layout.Context) layout.Dimensions { return a.management(gtx, false) }

func (a *App) updatesView(gtx layout.Context) layout.Dimensions { return a.management(gtx, true) }

func (a *App) empty(gtx layout.Context, title, body string) layout.Dimensions {
	return kit.Empty{Icon: iconInbox, Title: title, Body: body}.Layout(gtx, sharedTheme)
}

// codeBox holds text to copy, a step darker than the card around it.
func codeBox(gtx layout.Context, inset unit.Dp, content layout.Widget) layout.Dimensions {
	corner, border := float32(8), colors.line
	if !engraved() {
		corner = sharedTheme.Spec().Corner.Field
	}
	return surface(gtx, colors.bg, border, corner, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(inset).Layout(gtx, content)
	})
}

func (a *App) isChecking(appID string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.checking[appID]
}

func (a *App) inspect(item model.Application) {
	if a.isChecking(item.ID) || a.host.Distro == model.DistroUnknown {
		return
	}
	a.mu.Lock()
	a.checking[item.ID] = true
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		a.service.DetectInstalled(ctx, item, a.host.Distro)
		a.mu.Lock()
		delete(a.checking, item.ID)
		a.mu.Unlock()
		if a.win != nil {
			a.win.Invalidate()
		}
	}()
}

func (a *App) mergeCatalog(apps []model.Application) {
	const chunkSize = 512
	for start := 0; start < len(apps); start += chunkSize {
		end := start + chunkSize
		if end > len(apps) {
			end = len(apps)
		}
		a.catalog.Merge(apps[start:end])
	}
}

func (a *App) startCatalogRefresh() {
	a.loadInstallCounts()
	if a.softwareStarted == nil {
		a.softwareStarted = map[model.ProviderKind]bool{}
	}
	choices := a.sourceChoices()
	if choices.Customisations && !a.desktopSynced && a.desktopRefresh == nil && a.win != nil && os.Getenv("RYOSTORE_APP_PREVIEW") != "1" {
		updates := make(chan []desktopcatalog.Entry, 1)
		a.desktopRefresh = updates
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			entries, err := desktopcatalog.Refresh(ctx)
			if err != nil {
				log.Printf("Ryostore: using the bundled desktop catalogue: %v", err)
			}
			updates <- entries
			a.win.Invalidate()
		}()
	}
	start := func(kind model.ProviderKind, source string, limit time.Duration, load func(context.Context) ([]model.Application, int, error)) {
		if a.softwareStarted[kind] {
			return
		}
		a.softwareStarted[kind] = true
		a.catalogPending++
		a.catalogLoading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), limit)
			defer cancel()
			apps, total, err := load(ctx)
			if err == nil {
				a.mergeCatalog(apps)
			}
			a.catalogCh <- catalogResult{source: source, total: total, err: err}
			if a.win != nil {
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		}()
	}
	if choices.Flatpak {
		start(model.ProviderFlatpak, "Flathub", 90*time.Second, func(ctx context.Context) ([]model.Application, int, error) {
			items, total, err := (metadata.FlathubClient{}).SearchAll(ctx)
			if err != nil {
				return nil, 0, err
			}
			apps := catalog.FlathubApplications(items)
			_ = catalog.SaveFlathubCache(apps, total)
			return apps, total, nil
		})
	}
	if choices.Nix && catalog.NixAvailable() {
		start(model.ProviderNixProfile, "Nixpkgs", 15*time.Minute, func(ctx context.Context) ([]model.Application, int, error) {
			apps, err := catalog.NixApplications(ctx)
			return apps, len(apps), err
		})
	}
}

func (a *App) startScan(checkUpdates bool) {
	if a.host.Distro == model.DistroUnknown {
		return
	}
	if a.scanBusy {
		a.scanAgain = true
		a.scanUpdatesRequested = a.scanUpdatesRequested || checkUpdates
		return
	}
	a.scanBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		installed := a.service.ScanInstalled(ctx, a.host.Distro)
		var updates []service.Update
		if checkUpdates && ctx.Err() == nil {
			updates = a.service.ScanUpdates(ctx, a.host.Distro, installed)
		}
		a.scanCh <- scanResult{installed: installed, updates: updates, checked: checkUpdates}
		if a.win != nil {
			a.win.Invalidate()
		}
	}()
}

// loadMetadata fetches what an app's page shows: its words and every picture.
func (a *App) loadMetadata(item model.Application) {
	a.loadIcon(item)
	a.loadApplicationScreenshots(item)
	a.fetchMetadata(item)
	if data, ok := a.metadataFor(item.ID); ok {
		a.loadMediaFromMetadata(item.ID, data)
	}
}

// fetchMetadata asks Flathub about an app once.
func (a *App) fetchMetadata(item model.Application) {
	packageID := flatpakID(item)
	if packageID == "" || a.win == nil {
		return
	}
	a.mu.Lock()
	_, cached := a.metadata[item.ID]
	loading := a.metadataLoading[item.ID]
	failedAt := a.metadataFailedAt[item.ID]
	cooldown := !failedAt.IsZero() && time.Since(failedAt) < 45*time.Second
	if !cached && !loading && !cooldown {
		a.metadataLoading[item.ID] = true
	}
	a.mu.Unlock()
	if cached || loading || cooldown {
		return
	}
	go func(appID, flatpakID string) {
		metadataSlots <- struct{}{}
		defer func() { <-metadataSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		data, cached := metadata.LoadAppCache(flatpakID)
		var err error
		if !cached {
			data, err = (metadata.FlathubClient{}).App(ctx, flatpakID)
			if err == nil {
				_ = metadata.SaveAppCache(flatpakID, data)
			}
		}
		a.metadataCh <- metadataResult{appID: appID, data: data, err: err}
		if a.win != nil {
			a.win.Invalidate()
		}
	}(item.ID, packageID)
}

func (a *App) metadataFor(appID string) (metadata.FlathubApp, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	data, ok := a.metadata[appID]
	return data, ok
}

func (a *App) enriched(item model.Application) model.Application {
	data, ok := a.metadataFor(item.ID)
	if !ok {
		return item
	}
	if data.Name != "" {
		item.Name = data.Name
	}
	if data.Summary != "" {
		item.Summary = data.Summary
	}
	if data.Description != "" {
		item.Description = data.Description
	}
	if data.DeveloperName != "" {
		item.Developer = data.DeveloperName
	}
	if data.Icon != "" {
		item.Icon = data.Icon
	}
	return item
}

func uniqueApplicationsFromInstalled(items []service.Installed) []model.Application {
	seen := make(map[string]bool, len(items))
	out := make([]model.Application, 0, len(items))
	for _, item := range items {
		if seen[item.App.ID] {
			continue
		}
		seen[item.App.ID] = true
		out = append(out, item.App)
	}
	return out
}

func uniqueApplicationsFromUpdates(items []service.Update) []model.Application {
	seen := make(map[string]bool, len(items))
	out := make([]model.Application, 0, len(items))
	for _, item := range items {
		if seen[item.App.ID] {
			continue
		}
		seen[item.App.ID] = true
		out = append(out, item.App)
	}
	return out
}

func formatCount(value int) string {
	if value < 1000 {
		return fmt.Sprintf("%d", value)
	}
	text := fmt.Sprintf("%d", value)
	first := len(text) % 3
	if first == 0 {
		first = 3
	}
	var out strings.Builder
	out.WriteString(text[:first])
	for i := first; i < len(text); i += 3 {
		out.WriteByte(',')
		out.WriteString(text[i : i+3])
	}
	return out.String()
}

func choose[T any](condition bool, yes, no T) T {
	if condition {
		return yes
	}
	return no
}

func chooseColor(condition bool, yes, no color.NRGBA) color.NRGBA {
	if condition {
		return yes
	}
	return no
}

func transactionError(err error, output string) string {
	message := err.Error()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if len(line) > 180 {
			line = line[:177] + "..."
		}
		return message + "  ·  " + line
	}
	return message
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// shortError keeps the cause of a failed request to one short phrase.
func shortError(err error) string {
	text := err.Error()
	switch {
	case strings.Contains(text, "deadline exceeded"), strings.Contains(text, "Timeout"):
		return "timed out"
	case strings.Contains(text, "no such host"), strings.Contains(text, "network is unreachable"):
		return "offline"
	}
	if len(text) > 80 {
		text = text[:80] + "…"
	}
	return text
}
