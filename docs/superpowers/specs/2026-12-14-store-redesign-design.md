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

Five destinations, then Settings and Collapse at the foot:

| Destination | Holds |
|---|---|
| Discover | the front page |
| Creators | everyone who makes things for Ryoku |
| Desktop | every desktop item, with categories as chips on the page |
| Apps | Ryoku apps, Nixpkgs and Flatpak, with sources and categories as chips |
| Library | installed apps, installed desktop items and updates, with the number of updates |

The tree, its groups and "More components" go away. Every old category stays
reachable from the Desktop page: the nine main ones as chips, the rest behind
"More". View names that other programs or saved state use keep working and open
the matching page.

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

Popular categories leaves the front page because the Desktop page starts with
them.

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

- Payments, licences, accounts, ratings or install counts.
- Changing how anything is installed, updated or removed.
- The older Ryostore inside the shell.

## It has failed if

- Something that can be installed today can no longer be found.
- A sponsored card can be mistaken for something Ryoku recommends.
- The store feels slower to open.

## Approaches

1. **Tidy the tree.** Rename and regroup the 25 rows. Least work, but the
   sidebar stays the catalogue's index instead of a way around.
2. **Five destinations, categories on the pages.** Chosen. It is how people know
   stores, it gives creators their own place, and it reuses the pages that exist.
3. **Top tabs, no sidebar.** Fits fewer entries still, but every other Ryoku app
   uses a sidebar.

The owner chose the second from a clickable mockup.

## Left to the builder

Exact sizes, spacing and motion within `docs/lithic/styles.md` of the Ryoku
repository; how the navigation code is split; which existing tests describe the
old tree and are replaced.

## Proof it works

The existing tests for installing, updating and removing pass unchanged. New
tests cover: every catalogue entry is reachable from the five destinations; old
view names still open; search finds an app, an item and a creator; open,
reserved, booked, live, ended, closed and offline spots.
Pictures of every page in the four styles, light and dark, are looked at before
release.
