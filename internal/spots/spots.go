// Package spots reads the three sponsored cards sold on the booking page.
package spots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Page is where a spot is booked, and host the only one a spot's picture comes
// from.
const (
	Page = "https://" + host + "/spots"
	host = "ai.ryoku.dev"
)

const (
	maxBoard = 64 << 10
	// Every is how often the cards are asked for again.
	Every = time.Hour
)

type State string

const (
	Open     State = "open"
	Reserved State = "reserved"
	Booked   State = "booked"
	Live     State = "live"
)

type Spot struct {
	State   State     `json:"state"`
	Name    string    `json:"name"`
	Line    string    `json:"line"`
	Picture string    `json:"picture"`
	Link    string    `json:"link"`
	Start   time.Time `json:"start,omitzero"`
	End     time.Time `json:"end,omitzero"`
	Next    time.Time `json:"next,omitzero"` // the first free week of an open spot
}

// Board is what the booking page says about the spots; prices are US dollars.
type Board struct {
	Booking  bool   `json:"booking"`
	Launched bool   `json:"launched"` // weeks have dates once Ryoku v2 has one
	Week     int    `json:"week"`
	Month    int    `json:"month"`
	Spots    []Spot `json:"spots"`
}

func secure(raw, host string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && (host == "" || u.Host == host)
}

// Parse refuses an answer it can't show whole, and drops an address the store
// must not open.
func Parse(data []byte) (Board, error) {
	var b Board
	if len(data) > maxBoard {
		return Board{}, errors.New("the answer is too large")
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return Board{}, err
	}
	if len(b.Spots) != 3 || b.Week <= 0 || b.Month <= 0 {
		return Board{}, errors.New("not three spots with a price")
	}
	for i, s := range b.Spots {
		switch s.State {
		case Open:
			s = Spot{State: Open, Next: s.Next}
		case Reserved:
			s = Spot{State: Reserved}
		case Booked, Live:
			if strings.TrimSpace(s.Name) == "" {
				return Board{}, errors.New("a booked spot has no name")
			}
			if !secure(s.Picture, host) {
				s.Picture = ""
			}
			if !secure(s.Link, "") {
				s.Link = ""
			}
		default:
			return Board{}, fmt.Errorf("unknown state %q", s.State)
		}
		b.Spots[i] = s
	}
	return b, nil
}

// At is the spots now: one past its end is open, even in a saved copy.
func (b Board) At(now time.Time) []Spot {
	out := slices.Clone(b.Spots)
	for i, s := range out {
		if !s.End.IsZero() && !now.Before(s.End) {
			out[i] = Spot{State: Open}
		}
	}
	return out
}

// Shown says whether the row has anything to offer.
func (b Board) Shown(now time.Time) bool {
	return len(b.Spots) > 0 && (b.Booking || slices.ContainsFunc(b.At(now), func(s Spot) bool { return s.State != Open }))
}

func saved() string {
	root, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "ryostore-app", "spots.json")
}

// Saved is the last good answer, and whether it is too new to ask again.
func Saved() (Board, bool) {
	info, err := os.Stat(saved())
	if err != nil || info.Size() > maxBoard {
		return Board{}, false
	}
	data, err := os.ReadFile(saved())
	if err != nil {
		return Board{}, false
	}
	b, err := Parse(data)
	age := time.Since(info.ModTime())
	return b, err == nil && age >= 0 && age < Every
}

// Fetch asks the booking page and keeps a good answer. It sends nothing about
// who is asking.
func Fetch(ctx context.Context) (Board, error) { return fetch(ctx, "https://"+host+"/web/api/spots") }

func fetch(ctx context.Context, from string) (Board, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return Board{}, err
	}
	req.Header.Set("User-Agent", "Ryostore")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return Board{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Board{}, errors.New(res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBoard+1))
	if err != nil {
		return Board{}, err
	}
	b, err := Parse(data)
	if err != nil {
		return Board{}, err
	}
	// a cut-off copy fails to parse and is fetched again
	if path := saved(); path != "" && os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		_ = os.WriteFile(path, data, 0o600)
	}
	return b, nil
}
