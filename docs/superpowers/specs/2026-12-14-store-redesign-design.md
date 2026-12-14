# Ryostore redesign

Asked for on 14 December 2026. Work lands on `unstable-dev` only and reaches
everyone when Ryoku v2 becomes stable. The sponsored spots this makes room for
have their own design, kept privately.

## Why

The store should look and work like a proper store, be easy to find your way
around, and put the people who make things in front. It also has to be ready
for creators to sell items later.

Today the sidebar mixes about 25 destinations at one level. "Browse all"
appears twice. Creators are a filter row inside Customisation. What you have
installed is split over three pages. Search only covers the page you are on.
Featured cards show a version number where the maker's name belongs.

## What changes

### Sidebar

A file tree like the one in Ryoku Settings (`ryoku/hub/quickshell/components/nav/`
in the Ryoku repository), which the owner picked over five plain entries with
chips. From the top: the mark, "Ryostore" and a collapse-all button; the search
field; the folders; the person's picture and name at the foot, with Settings.

| | Folder | Gloss | Holds |
|---|---|---|---|
| 00 | Discover | 発見 | the front page, no children |
| 01 | Creators | 作者 | each creator with picture and number of items, then "All" |
| 02 | Shells | 外殻 | Subshells, Bars, Docks, Launchers, Widgets, Sidebars, Overviews |
| 03 | Look | 外観 | Rices, Colour themes, Lock screens, Fastfetch, Presets |
| 04 | Panels | 盤面 | settings, notifications, wallpaper pickers, on-screen displays, power menus, clipboard, recording, authentication, keybind guides |
| 05 | Apps | 応用 | Ryoku apps, Nixpkgs, Flatpak, Creative, Gaming, Development |
| 06 | Library | 書庫 | Installed, Updates |

- One folder is open at a time. Opening a page opens its folder. Pressing an open
  folder closes it.
- Each row carries its number of items. Library carries a dot while there are
  updates. An empty category has no row, except Rices, whose
  page says how to share the first one.
- Arrow keys move, right opens, left closes or goes to the folder, Enter opens the
  page. `/` and Ctrl+F go to search.
- In Lithic: numerals, leader lines, kanji and branch lines. In Material, Adwaita
  and Fluent: icon, name, number and a chevron, without numerals, kanji or lines.
- Narrow windows keep the folders' icons; pressing one opens the tree over the page.

A page starts with where it is, "Shells / Subshells" (with its number and the
ruler in Lithic only), then its title, one sentence, the number of items and
makers, and a picture. Two menus, the maker and the order, replace the chips.

View names that other programs or saved state use keep working and open the
matching page.

### Search

One field, one answer: results from desktop items, apps and creators, in three
groups, from any page. Ctrl+F still focuses it. Clearing it returns to the page
you were on.

### Discover, in order

1. The banner, as now, with the maker's name and picture.
2. Featured subshells: three cards with picture, name, maker and a button.
3. Sponsored: three large cards (see "Sponsored spots").
4. Creators: three creators with their picture and number of items, and "See all".
5. New from creators: the newest submissions, by the date each was accepted. That
   date joins `internal/ui/submissions.json`, so an update doesn't make an item new
   again.
6. Built for Ryoku, then the software rows, as now.

Popular categories leaves the front page because the tree names every one.

### Creators

- The page opens with one highlighted creator and three of their items. The
  highlight changes every week among creators with at least three items, worked
  out from the date, so nobody has to choose it.
- Below it: everyone, then the newest items with their makers, then a strip
  that opens the guide for making something for Ryoku.
- A creator's own page keeps its filters and gains a header with their picture,
  name, number of items and GitHub link.
- A maker's name on any card or page opens their page.

The maker stays what `docs/SUBMISSIONS.md` says: the person who submitted the
item to Ryoku. The original author is named on the item's page. An item without a
submission shows the catalogue's author as plain text, without a page.

### Cards

One card for a desktop item everywhere: picture, name, maker, one button. The
button says Get, Installed or Update.

### Profile

The Ryoku account already used by Ryoku Settings, read with
`ryoku-hub account status`. The store never sees a password or a token, and
everything else in it works without an account.

- **At the foot of the sidebar:** picture and name, or "Sign in".
- **Quick look:** pressing it shows the name, "Ryoku account" and whether GitHub is
  connected, how many items are in the store and in review, sponsored spots with
  their step (Sent, Approved, Paid, Live), then "Your page" and "Manage account",
  which opens the account website.
- **Your page:** the creator page others see, plus what only the owner of it sees:
  items in review and sponsored spots.
- **Without GitHub connected:** one line saying why to connect it, and a button to
  the account website. Not signed in: a button that opens Ryoku Account in Ryoku
  Settings. On a computer without `ryoku-hub` the row is Settings only.

Items are matched by the GitHub name the account service confirms, never by a name
somebody types. "In review" is the person's open pull requests on the public
Ryostore repository. Bookings come from the spots service. Each of these three is
left out, not shown as zero, while its service doesn't answer.

### Ready to sell, without selling

Every item shows its maker, every maker with a submission has a page, and every
card has one button whose label can become a price. That is all that is built now.

The catalogue format doesn't change. Installed versions refuse a catalogue with a
field they don't know, so one added `price` would leave them without a store.
When selling comes, priced items go in a file of their own that older versions
never read, so they can't be handed out for free either.

### Sponsored spots

The app reads `https://promote.ryoku.dev/spots.json` when Discover opens, at
most once an hour, and keeps the last good copy. Three cards, always three:

- **Open:** "Put your project here", "A GitHub repository or a website", the
  price, and "Book this spot", which opens the booking page in the browser.
- **Booked:** the project's picture, name and line, marked "Booked", with "Goes
  live with Ryoku v2" or its start date. It is not a link yet.
- **Live:** the same card with a "GitHub" or "Visit" button.

A card shows this week's booking, or launch week's before v2. With none it is
open and names the next free week. A booking that isn't approved yet shows only
"Reserved", with nothing the buyer wrote. While booking is closed, open cards say
"Booking opens soon" without a button, and the row is hidden if no spot is booked
either.

The heading says "Sponsored" in every style. The app loads pictures from
promote.ryoku.dev only, never from the advertiser, sends nothing about the
person, and opens links in the browser only on a click. Only `https` links are
opened. With no connection and no saved copy, the whole row is left out. A live
spot past its end date is drawn as open, even from a saved copy.

## Goals

- Any page within two clicks of any other.
- A maker or author visible on every desktop item.
- Same behaviour in Lithic, Material, Adwaita and Fluent, light and dark, with
  reduced motion, with a keyboard, and at the smallest window size.

## Not in this work

- Payments, licences, ratings or install counts. Signing in inside the store: that
  stays in Ryoku Settings.
- Changing how anything is installed, updated or removed.
- The older Ryostore inside the shell.

## It has failed if

- Something that can be installed today can no longer be found.
- A sponsored card can be mistaken for something Ryoku recommends.
- The store feels slower to open.

## Approaches

1. **Tidy the tree.** Rename and regroup the 25 rows. Least work, but the
   sidebar stays the catalogue's index instead of a way around.
2. **Five destinations, categories as chips.** Shown as a mockup and turned down:
   the sidebar and the chip rows looked bad.
3. **A file tree in folders.** Chosen from a mockup on 14 December 2026. It matches
   Ryoku Settings, keeps every category one press away, and needs no chips.

## Left to the builder

Exact sizes, spacing and motion within `docs/lithic/styles.md` of the Ryoku
repository; how the navigation code is split; which existing tests describe the
old tree and are replaced.

## Proof it works

The existing tests for installing, updating and removing pass unchanged. New
tests cover: every catalogue entry is reachable from the tree; old
view names still open; search finds an app, an item and a creator; open,
reserved, booked, live, ended, closed and offline spots; the profile signed in,
signed out, without GitHub and without `ryoku-hub`; the tree by keyboard.
Pictures of every page in the four styles, light and dark, are looked at before
release.
