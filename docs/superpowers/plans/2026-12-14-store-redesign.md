# Store Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give Ryostore the approved file-tree sidebar, one search for everything, and a front page, cards and pages that put the people who make things first.

**Architecture:** Everything stays in `internal/ui`, one package. The tree's contents move out of `unified.go` into `tree.go`, as data built from the catalogue; the existing row drawing (`treeRow`, `navRow`) and fold animation are kept. Pages read their title, breadcrumb, sentence and counts from that same data, so the sidebar and the page can't disagree.

**Tech Stack:** Go 1.27, Gio, the vendored Lithic kit in `third_party/lithic` (`kit.Picker`, `kit.Segmented`, `kit.Click`). No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-14-store-redesign-design.md`

**Not here:** "Sponsored spots" and "Profile" need services that don't exist yet. They get their own plan together with those services. This plan leaves the sidebar foot and the Discover order ready for them and draws nothing in their place.

## Global Constraints

- Work only on `unstable-dev`. Pushing publishes a prerelease, so push once, after Task 8.
- Four styles (Lithic, Material, Adwaita, Fluent), light and dark, reduced motion. Colours come from `colors` and the theme, corners from the theme. Only `engraved()` may decide whether numerals, kanji, guides and the ruler are drawn.
- The catalogue format doesn't change. `cmd/ryostore-content` isn't touched.
- Installing, updating and removing keep their code and their tests unchanged.
- View ids already in use keep working: `discover`, `browse`, `creators`, `installed`, `updates`, `preferences`, `desktop:<category>`, `desktop:all`, `desktop:installed`.
- A maker is the `login` from `submissions.json`; `docs/SUBMISSIONS.md` is the rule.
- Comments are short and say why. Commit subjects follow the log (`feat(ui): ...`), without attribution trailers. Identity: `git -c user.name=neur0map -c user.email=90535780+neur0map@users.noreply.github.com commit`.

## Review Focus

1. **Sources turned off in Settings.** Every mix of the four switches: no empty folder, no row to a disabled page. Task 1.
2. **The catalogue refreshes while a page is open.** Counts and creators change; the open folder, the selected row and the scroll position stay. Task 1.
3. **A search that finds nothing, or only creators.** A clear empty page, and no heading above an empty group. Task 4.
4. **An item without a submission.** Plain author name, or nothing when there is no author. Never a link, and never "by" with nothing after it. Task 5.
5. **The smallest window, 760 by 600, and the collapsed rail.** Every folder reachable, nothing overlapping. Tasks 2 and 3.

## File Structure

| File | Job |
|---|---|
| `internal/ui/tree.go` (new) | what the tree holds: folders, rows, counts, which row is open |
| `internal/ui/tree_test.go` (new) | its tests |
| `internal/ui/unified.go` | loses the tree's data; keeps row drawing and desktop pages |
| `internal/ui/pagehead.go` (new) | breadcrumb, title, sentence, counts, the two menus |
| `internal/ui/search.go` (new) | one search over items, apps and creators, and its page |
| `internal/ui/card.go` (new) | the one card for a desktop item, with maker and button |
| `internal/ui/creators.go`, `creator_detail.go` | the new Creators page |
| `internal/ui/storefront.go` | Discover's new order |

---

### Task 1: What the tree holds

**Files:**
- Create: `internal/ui/tree.go`, `internal/ui/tree_test.go`
- Modify: `internal/ui/unified.go:109-310,413-466`, `internal/ui/brand.go:27-44`, `internal/ui/storefront.go:192-233`, `internal/ui/sheet.go:78-224`, `internal/ui/app.go` (fields `collapsedGroups`, `moreDesktopCategories`)
- Test: `internal/ui/tree_test.go`; replace `TestNavigationTreeCollapsesNestedGroups` in `polish_test.go`, and the old group ids in `TestNavigationGroupAnimationAndDesktopLayouts` and `TestSourceChoicesHideInstalledCategories`

**Interfaces:**
- Produces:
  ```go
  type treeRowSpec struct {
      id, view, title, gloss string
      source, category       string // for the rows that open viewBrowse
      creator                string // for the rows that open a creator's page
      count                  int    // -1 hides it
  }
  type treeFolder struct {
      id, numeral, title, gloss string
      rows                      []treeRowSpec // empty for Discover
  }
  func (a *App) tree() []treeFolder
  func (a *App) openRow() (folder treeFolder, row treeRowSpec, ok bool) // the row of the page on show
  func (a *App) openTreeRow(r treeRowSpec)
  func (a *App) toggleFolder(id string)
  ```
  and the field `openFolder string`, which replaces `collapsedGroups` and `moreDesktopCategories`. `marketNavigation()` stays, as the flat list of what is on show.

**Values.** Folder ids `discover`, `creators`, `shells`, `look`, `panels`, `apps`, `library`, numbered `00` to `06`, glosses `発見 作者 外殻 外観 盤面 応用 書庫`.

| Folder | Rows, in order |
|---|---|
| creators | each profile from `creatorProfiles()` with `total()`, then "All" → `viewCreators` with the number of creators |
| shells | subshells, bar "Bars", dock "Docks", launcher "Launchers", desktopWidgets "Widgets", sidebar "Sidebars", overview "Overviews" |
| look | rice "Rices", colorscheme "Colour themes", lockscreen "Lock screens", fastfetch "Fastfetch", preset "Presets" |
| panels | settings, notification, wallpaperPicker, osd, powerMenu, clipboard, recording, polkit, cheatsheet, with their labels from `desktopcatalog.Categories` |
| apps | "Ryoku apps" (source `nix-flake`), "Nixpkgs" (`nix-profile`), "Flatpak" (`flatpak`), "Creative" (category `Graphics`), "Gaming", "Development" |
| library | "Installed" → `viewInstalled`, "Updates" → `viewUpdates` |

A desktop row's count is `len(desktopcatalog.BrowseFilter(a.desktopEntries, id, ""))`. The three app categories use -1. A desktop row with a count of 0 is left out, except `rice`. Folders without rows are left out, except Discover. With software off and customisation on, "Installed" opens `desktop:installed` and there is no "Updates". `desktop:all` belongs to no row; it opens no folder.

- [ ] **Step 1: Write the failing tests** in `tree_test.go`, on `storefrontFixture` with `a.desktopEntries` from `desktopcatalog.Load()`:

  ```go
  func TestEveryCategoryHasOnePlaceInTheTree(t *testing.T)
  // each desktopcatalog.Categories id is in exactly one of the const lists behind shells, look, panels

  func TestEveryCatalogueEntryIsReachable(t *testing.T)
  // for every entry e: desktopcatalog.BrowseFilter over some tree row's category contains e.ID(),
  // or a row of the same Release.ID does (BrowseFilter hides twins on purpose)

  func TestTheTreeFollowsTheSources(t *testing.T)
  // all 16 switch masks: no folder but discover without rows; every row's view passes viewEnabled
  // after openTreeRow; mask 0 gives no folders at all

  func TestOneFolderIsOpenAtATime(t *testing.T) {
      a.toggleFolder("shells"); a.toggleFolder("look")
      // openFolder == "look"; toggling it again gives ""
      a.navigate(desktopPrefix + "dock") // openFolder == "shells"
      a.openCreator("aethctl")           // openFolder == "creators", openRow().row.creator == "aethctl"
      a.navigate(desktopPrefix + "all")  // openFolder unchanged, openRow ok == false
  }

  func TestARefreshKeepsThePlace(t *testing.T)
  // open desktop:dock, set desktopList.Position.First = 2, replace a.desktopEntries by one more
  // entry: openFolder, openRow().row.id and Position are the same, the dock count is one higher
  ```
- [ ] **Step 2: Run** `go test ./internal/ui -run 'Tree|Reachable|OneFolder|ARefresh|OnePlace'`. Expected: build failure, `a.tree undefined`.
- [ ] **Step 3: Implement `tree.go`** and delete `marketNavGroups`, `navGroupSpec`, `marketNavNode`, `primaryDesktopCategoryCount`, `navGroupHoldsSelection` and `softwareViewLabel`. `marketNav`, `animatedNavRow`, `marketNavigation` and `animatedMarketNavigation` are built from `tree()`. `navigate` sets `openFolder` from `openRow`. `navRowDecoration` and `currentSheetMeta` read numeral (`02`, row `02.1`), names and glosses from the tree; category glosses stay in `desktopCategoryGloss`. `updates` keeps its lit count, and the closed Library folder gets the same mark while there are updates. Creator rows draw `creatorAvatar` at 20 in place of the icon.
- [ ] **Step 4: Move the old tests to the new ids** and run `go test ./internal/ui`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ui): hold the sidebar as folders, one open at a time`

### Task 2: The tree under the hand

**Files:**
- Modify: `internal/ui/navigation.go:171-258,381-491`, `internal/ui/unified.go` (`marketNavRows`, `treeRow`), `internal/ui/app.go:617-628`
- Test: `internal/ui/tree_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces: `func treeStep(rows []marketNav, from int, k key.Name) (to int, open, shut bool)`, plain logic without drawing.

- [ ] **Step 1: Write the failing tests**

  ```go
  func TestTreeKeys(t *testing.T) {
      // rows: discover, shells (open), subshells, bar, look (closed)
      // Down from discover -> 1; Up from discover -> -1 (goes to search); Down from the last row stays
      // Left on bar -> its folder, index 1; Left on the open folder -> shut; Left on a closed one stays
      // Right on look -> open; Right on the open shells -> 2; Right on a leaf stays
  }
  func TestTheRailOpensTheTree(t *testing.T)
  // width 760: the rail shows the seven folders and no children; pressing "look" opens the tree with
  // look open and keeps a.view; choosing a row there closes the tree again
  ```
- [ ] **Step 2: Run** `go test ./internal/ui -run 'TreeKeys|TheRail'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Key filters on the focused row's click; focus moves with `key.FocusCmd`; the list scrolls the focused row into view. In the compact rail only folders are drawn, and a press sets `navigationExpanded` and `openFolder`. `/` goes to search when no editor has focus, as Ctrl+F does. Ctrl+1 to 5 open Discover, Creators, Subshells, Ryoku apps and Installed.
- [ ] **Step 4: Match the approved drawing.** Compare with Ryoku Settings' `NavFolder.qml` and `NavRow.qml`: folder lines 34 high, children 30, guide at 16, the mark under the open row, the closed folder of the open page shown in the accent. Other styles: 20 wide icons, a turning chevron, no numerals, kanji or lines.
- [ ] **Step 5: Run** `go test ./internal/ui`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(ui): move through the sidebar by keyboard and from the narrow rail`

### Task 3: The top of every page

**Files:**
- Create: `internal/ui/pagehead.go`, `internal/ui/pagehead_test.go`
- Modify: `internal/ui/app.go:778-816` (`header`), `internal/ui/unified.go:638-688` (`desktopPage`), `internal/ui/browse.go:119-250`, `internal/ui/management.go`
- Test: `internal/ui/pagehead_test.go`, `styles_test.go`

**Interfaces:**
- Produces:
  ```go
  func (a *App) pageHead(gtx layout.Context) layout.Dimensions
  func pageSentence(view, source, category string) string
  type itemOrder int // orderNewest, orderName, orderMaker
  func (a *App) makersOf(entries []desktopcatalog.Entry) []string
  func arrange(entries []desktopcatalog.Entry, maker string, order itemOrder) []desktopcatalog.Entry
  func acceptedAt(id string) time.Time // zero when unknown
  ```
  Fields `pageMaker string`, `pageOrder itemOrder`, `makerPicker`, `orderPicker kit.Picker`, `installedKind kit.Segmented`.

- [ ] **Step 1: Add `"accepted": "YYYY-MM-DD"`** to every entry of `submissions.json`: the merge date of its recorded pull request, read once with `gh api repos/<repo>/pulls/<pr> --jq .merged_at`. Add the field to `submissionCredit` and one sentence to `docs/SUBMISSIONS.md`.
- [ ] **Step 2: Write the failing tests**

  ```go
  func TestEverySubmissionHasItsDate(t *testing.T)     // all 38 parse and are not in the future
  func TestArrange(t *testing.T)
  // newest: by accepted date, undated last, ties by name; maker "aethctl" keeps only their items;
  // the input slice is not reordered
  func TestEveryPageSaysWhatItHolds(t *testing.T)       // each row of tree(): pageSentence is not empty
  func TestTheMenusGoBackOnANewPage(t *testing.T)       // navigate clears pageMaker and pageOrder
  func TestInstalledHoldsAppsAndDesktop(t *testing.T)
  // both kinds of source on: the segments "Apps" and "Desktop" switch between viewInstalled and
  // desktop:installed, and openRow is library/installed for both; with one kind there are no segments
  ```
- [ ] **Step 3: Run** `go test ./internal/ui -run 'Submission|Arrange|EveryPage|TheMenus|InstalledHolds'`. Expected: FAIL.
- [ ] **Step 4: Implement.** Top to bottom: "Shells / Subshells", with "§ 02.1" and `kit.TickRuler` only when `engraved()`; the title at 28; the sentence; "16 items, 5 makers"; and, 200 wide at the end when the page is at least 900 wide, the artwork of the page's first item. Then the two pickers, "Any creator" and "Newest". Delete `categoryControls` and `browseCatTabStrip` with their fields: the tree's app categories and the Sources menu cover them. "Sources & categories" becomes "Sources".
- [ ] **Step 5: Run** `go test ./internal/ui`. `TestPagesLayOutInEveryStyle` covers 1280 and 760 wide in four styles; add the pages `desktop:subshells` and `desktop:installed` to it. Expected: PASS.
- [ ] **Step 6: Commit** `feat(ui): say where you are and choose by maker and date`

### Task 4: One search

**Files:**
- Create: `internal/ui/search.go`, `internal/ui/search_test.go`
- Modify: `internal/ui/app.go:649-720,818-893`, `internal/ui/unified.go` (`desktopPage`), `internal/ui/creators.go:346-391`

**Interfaces:**
- Produces:
  ```go
  type searchResult struct {
      items    []desktopcatalog.Entry
      apps     []model.Application
      creators []creatorProfile
  }
  func (a *App) search(query string) searchResult // cached by query and catalogEpoch
  func (a *App) searching() bool                  // text in the field, no detail open, not in Settings or setup
  func (a *App) searchPage(gtx layout.Context) layout.Dimensions
  ```

- [ ] **Step 1: Write the failing tests**

  ```go
  func TestSearchFindsItemsAppsAndCreators(t *testing.T)
  // "glasspane" -> first item Glasspane; "blender" -> app blender; "AETHCTL " -> creator aethctl and
  // their items, from viewDiscover, viewUpdates and desktop:dock alike
  func TestSearchKeepsToTheSources(t *testing.T)   // customisation off -> no items; software off -> no apps
  func TestClearingTheSearchGoesBack(t *testing.T) // a.view and desktopList.Position as before
  func TestOpeningAResultAndGoingBack(t *testing.T) // detail open, then closed: the results again, same text
  func TestNothingFoundSaysSo(t *testing.T)
  // "zzzz" -> the semantics contain `Nothing found for "zzzz"` and none of the three headings
  ```
- [ ] **Step 2: Run** `go test ./internal/ui -run Search`. Expected: FAIL.
- [ ] **Step 3: Implement.** Groups "For your desktop", "Apps", "Creators"; six each, then "Show all 23". An item also matches its maker's login. An exact name comes first, then names starting with the text, then the rest. `a.view` never changes while typing: the old jump to `viewBrowse` in `framedSheet` goes. The field always says "Search Ryostore".
- [ ] **Step 4: Run** `go test ./internal/ui`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ui): search items, apps and creators from anywhere`

### Task 5: One card

**Files:**
- Create: `internal/ui/card.go`, `internal/ui/card_test.go`
- Modify: `internal/ui/unified.go:731-782` (`desktopTile` moves here), `internal/ui/creators.go:203-252`

**Interfaces:**
- Produces:
  ```go
  func (a *App) maker(e desktopcatalog.Entry) (name string, linked bool)
  type cardAction int // cardGet, cardInstalled, cardUpdate
  func (a *App) cardAction(e desktopcatalog.Entry) cardAction
  ```
  `desktopTile(gtx, e)` keeps its name and signature, so every page gets the new card.

- [ ] **Step 1: Write the failing tests**

  ```go
  func TestMaker(t *testing.T)
  // arcane -> "aethctl", true; iris has no submission -> its Release.Author, false;
  // no submission and no author -> "", false
  func TestCardAction(t *testing.T)
  // no receipt -> cardGet; a receipt with the same version -> cardInstalled;
  // a receipt with an older version -> cardUpdate
  func TestTheCardHasThreeTargets(t *testing.T)
  // pressing the picture opens the item, the maker opens their page, the button opens the item;
  // none lies inside another; an unlinked maker isn't pressable
  ```
- [ ] **Step 2: Run** `go test ./internal/ui -run 'Maker|Card'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Picture 16:9; name; a row with a 20 wide avatar, the maker, and the button "Get", "Installed" or "Update". The version leaves the card and stays on the item's page. "Get" opens the item, where the existing install flow and its checks are; nothing is installed from a card. All cards in a row have one height.
- [ ] **Step 4: Run** `go test ./internal/ui`. Expected: PASS, with the overlap check of `TestPagesLayOutInEveryStyle`.
- [ ] **Step 5: Commit** `feat(ui): show the maker on every card`

### Task 6: Discover

**Files:**
- Modify: `internal/ui/storefront.go:44-100`, `internal/ui/promotion.go:21-51,220-333`, `internal/ui/unified.go:1136-1159,1750-1814`
- Test: `internal/ui/discover_test.go` (new)

**Interfaces:**
- Consumes: `desktopTile` (Task 5), `arrange` and `acceptedAt` (Task 3), `creatorProfiles`.
- Produces: `type discoverSection struct { id, title string; build layout.Widget }` and `func (a *App) discoverSections() []discoverSection`, so that the sponsored row can be put after `featured` later.

- [ ] **Step 1: Write the failing tests**

  ```go
  func TestDiscoverOrder(t *testing.T)
  // ids: featured, creators, new, ryoku, creative, gaming, everyday; without customisation the first
  // three are gone (creators stays if Ryoku apps are on); without software the last three are
  func TestNewFromCreators(t *testing.T)
  // three whole collections by accepted date, newest first, none without a date, none already featured
  func TestTheBannerNamesTheMaker(t *testing.T) // arcane's slide has a link "View submissions by aethctl"
  ```
- [ ] **Step 2: Run** `go test ./internal/ui -run 'Discover|NewFrom|TheBanner'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Delete `componentDiscoveryWithMark`. "Creators" shows three profiles (picture, name, number of items) and "See all". "New from creators" shows three cards.
- [ ] **Step 4: Run** `go test ./internal/ui`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ui): lead Discover with the people who make things`

### Task 7: Creators

**Files:**
- Modify: `internal/ui/creators.go:254-391`, `internal/ui/creator_detail.go:94-234`
- Test: `internal/ui/creators_test.go`, `creator_filter_test.go`

**Interfaces:**
- Produces: `func featuredCreator(profiles []creatorProfile, now time.Time) (creatorProfile, bool)`.

- [ ] **Step 1: Write the failing tests**

  ```go
  func TestTheHighlightedCreatorChangesByWeek(t *testing.T)
  // only creators with total() >= 3; the same answer from Monday 00:00 to Sunday 23:59 UTC; another
  // next week; each eligible creator once in n weeks; also right across New Year; none eligible -> false
  func TestTheCreatorsPageInOrder(t *testing.T) // highlight with 3 items, everyone, newest, "Make something for Ryoku"
  ```
- [ ] **Step 2: Run** `go test ./internal/ui -run 'Highlighted|TheCreatorsPage'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The week is whole days since Monday 5 January 1970 divided by seven, taken modulo the eligible creators sorted by name. The strip opens `https://ryoku.dev/develop` with `openLink`. A creator's page keeps its GitHub button and "Show more"; its filter chips become a picker, "Everything (22)".
- [ ] **Step 4: Run** `go test ./internal/ui`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ui): give creators a front page of their own`

### Task 8: Look at it, then hand it over

**Files:**
- Modify: `README.md`, `packaging/dev.ryoku.Ryostore.metainfo.xml` (release note and screenshots), `VERSION`
- In `Ryoku-dev/ryoku`, on `unstable-dev` from a worktree: `release/packages/ryoku-desktop/ryostore-source.sh`, and any page under `docs/` that names the old sidebar

- [ ] **Step 1:** Draw every page in the four styles, light and dark, at 1440 by 900 and 760 by 600, and look at each picture beside the approved mockups. Fix what differs; write down anything left.
- [ ] **Step 2:** Run the built app on the desktop: open each folder by mouse and by keyboard, search, open a creator, install and remove one small item, switch the style while it is open, turn on reduced motion.
- [ ] **Step 3:** Measure the start, old build against new: time to the first frame, five runs each. Expected: not slower by more than 10%.
- [ ] **Step 4:** `make test vet build`. Expected: all pass.
- [ ] **Step 5:** A fresh reviewer reads the whole range against the spec. Fix what it finds.
- [ ] **Step 6:** Show the owner the pictures. Push after their word: one push to the app's `unstable-dev`, wait for its release, then move Ryoku's pin with `Note: New: Ryostore has a new look, with a folder sidebar, one search and pages for creators.`
