package ui

import (
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/spots"
)

func spotBoard() spots.Board {
	link := "https://example.org/repo"
	return spots.Board{Booking: true, Week: 10, Month: 30, Spots: []spots.Spot{
		{State: spots.Open}, {State: spots.Reserved}, {State: spots.Booked, Name: "Example repo", Line: "Finds files.", Link: link},
	}}
}

type answers func(*http.Request) (*http.Response, error)

func (f answers) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Reopening the store has to show a spot booked a moment ago.
func TestASavedCopyDoesNotStopTheStoreAsking(t *testing.T) {
	a := treeFixture(t)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	saved := filepath.Join(cache, "ryostore-app", "spots.json")
	const open = `{"booking":true,"week":10,"month":30,"spots":[{"state":"open"},{"state":"open"},{"state":"open"}]}`
	if err := os.MkdirAll(filepath.Dir(saved), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(saved, []byte(open), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := make(chan struct{}, 4)
	was := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = was })
	http.DefaultClient.Transport = answers(func(*http.Request) (*http.Response, error) {
		defer func() { asked <- struct{}{} }()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(strings.Replace(open, `"open"`, `"booked","name":"Repo"`, 1)))}, nil
	})
	a.win = new(app.Window)
	now := time.Now()
	a.loadSpots(now)
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the saved copy kept the store from asking")
	}
	for end := time.Now().Add(2 * time.Second); a.spotBoard().Spots[0].State != spots.Booked; {
		if time.Now().After(end) {
			t.Fatal("the booked spot never showed")
		}
		time.Sleep(time.Millisecond)
	}
	a.loadSpots(now.Add(time.Minute))
	a.loadSpots(now.Add(5 * time.Minute))
	<-asked
	time.Sleep(50 * time.Millisecond)
	if len(asked) != 0 {
		t.Fatal("asked again within five minutes")
	}
}

func TestSponsoredComesAfterFeatured(t *testing.T) {
	a := treeFixture(t)
	ids := func() (out []string) {
		for _, s := range a.discoverSections() {
			out = append(out, s.id)
		}
		return
	}
	if slices.Contains(ids(), "sponsored") {
		t.Fatal("the row is there without an answer")
	}
	a.spots = spotBoard()
	if got := ids(); got[0] != "featured" || got[1] != "sponsored" {
		t.Fatalf("%v", got)
	}
}

func TestSpotCards(t *testing.T) {
	a := treeFixture(t)
	a.spots = spotBoard()
	var opened []string
	browser := openLink
	openLink = func(url string) { opened = append(opened, url) }
	defer func() { openLink = browser }()
	w := newStoreWindow(a, image.Pt(1280, 1800))
	w.click(t, "Book this spot")
	if !slices.Equal(opened, []string{spots.Page}) {
		t.Fatalf("booking opened %v", opened)
	}
	if _, ok := w.find("Visit"); ok {
		t.Error("a booked spot is already a link")
	}

	a.spots.Spots[2].State, a.spots.Spots[2].End = spots.Live, time.Now().AddDate(0, 0, 3)
	w.frames()
	w.click(t, "Visit")
	if len(opened) != 2 || opened[1] != "https://example.org/repo" {
		t.Fatalf("the live spot opened %v", opened)
	}
	a.spots.Spots[2].Link = "https://github.com/example/repo"
	w.frames()
	if _, ok := w.find("Visit"); ok {
		t.Error("a repository's button does not say GitHub")
	}

	a.spots.Booking = false
	w.frames()
	if _, ok := w.find("Book this spot"); ok {
		t.Error("a closed row still takes bookings")
	}
}

func TestSpotsHaveOneHeight(t *testing.T) {
	a := treeFixture(t)
	for name, card := range map[string]func(layout.Context) layout.Dimensions{
		"open": func(gtx layout.Context) layout.Dimensions {
			return a.openSpot(gtx, 0, spots.Spot{State: spots.Open}, spotBoard())
		},
		"reserved": a.reservedSpot,
		"booked":   func(gtx layout.Context) layout.Dimensions { return a.takenSpot(gtx, 1, spotBoard().Spots[2], false) },
		"live": func(gtx layout.Context) layout.Dimensions {
			return a.takenSpot(gtx, 2, spots.Spot{State: spots.Live, Name: "Site", Line: strings.Repeat("words ", 13), Link: "https://example.org"}, true)
		},
	} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Min: image.Pt(360, 332), Max: image.Pt(360, 900)}}
		if got := card(gtx).Size; got != image.Pt(360, 332) {
			t.Errorf("%s is %v", name, got)
		}
	}
}

func TestSpotDates(t *testing.T) {
	feb := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		spot     spots.Spot
		launched bool
		want     string
	}{
		{spots.Spot{State: spots.Booked}, false, "Goes live with Ryoku v2"},
		{spots.Spot{State: spots.Booked, Start: feb}, true, "Goes live 1 February"},
		{spots.Spot{State: spots.Open}, false, "Goes live with Ryoku v2"},
		{spots.Spot{State: spots.Open, Next: feb}, true, "Free from 1 February"},
		{spots.Spot{State: spots.Open}, true, ""},
		{spots.Spot{State: spots.Live, Link: "https://www.example.org/a?b=c"}, true, "example.org"},
	} {
		if got := spotNote(tc.spot, tc.launched); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.spot, got, tc.want)
		}
	}
	if strings.Contains(spots.Page, "?") {
		t.Error("the booking link carries something")
	}
}

// A booking runs for four weeks, not a calendar month.
func TestTheSpotPriceSaysHowLong(t *testing.T) {
	a := treeFixture(t)
	a.setSpots(spots.Board{Booking: true, Week: 10, Month: 30, Spots: []spots.Spot{{State: spots.Open}, {State: spots.Open}, {State: spots.Open}}})
	w := newStoreWindow(a, image.Pt(1280, 1600))
	// on two lines, because one is too long for the card
	if !strings.Contains(w.labels(), "$10 a week\n$30 for 4 weeks") {
		t.Error("the price is missing or says a month")
	}
}
