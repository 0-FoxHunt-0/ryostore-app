package desktopcatalog

import (
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

//go:embed registry.json
var registry []byte

//go:embed fastfetch.json
var fastfetchRegistry []byte

//go:embed lockscreens.json
var lockscreenRegistry []byte

//go:embed artwork.json
var artworkRegistry []byte

//go:embed revision.txt
var revision string

type Part struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Files int    `json:"files"`
}

type Release struct {
	StoreBase string `json:"-"`
	// Unstable is a release only the unstable track has, offered to a stable
	// machine. The Store marks it and asks before installing it.
	Unstable      bool                `json:"-"`
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Version       string              `json:"version"`
	Author        string              `json:"author"`
	Official      bool                `json:"official"`
	Upstream      string              `json:"upstream"`
	Origin        string              `json:"origin"`
	License       string              `json:"license"`
	Summary       string              `json:"summary"`
	Description   string              `json:"description"`
	Path          string              `json:"path"`
	Manifest      string              `json:"manifest"`
	ManifestSHA   string              `json:"manifestSha256"`
	Preview       string              `json:"preview"`
	Screenshots   []string            `json:"screenshots"`
	ArtworkByPart map[string][]string `json:"-"`
	Parts         map[string]Part     `json:"parts"`
	Metadata      struct {
		ComponentsOnly bool `json:"componentsOnly"`
	} `json:"metadata"`
	DownloadPaused      bool   `json:"downloadPaused"`
	DownloadPauseReason string `json:"downloadPauseReason"`
}

type Entry struct {
	Release  Release
	Part     string
	Category string
	Name     string
}

type Category struct{ ID, Label string }

var Categories = []Category{
	{"subshells", "Subshells"}, {"rice", "Rices"}, {"bar", "Bars"}, {"colorscheme", "Colour themes"},
	{"launcher", "App launchers"}, {"desktopWidgets", "Widgets"}, {"dock", "Docks"},
	{"fastfetch", "Fastfetch"}, {"lockscreen", "Lock screens"}, {"settings", "Settings panels"}, {"notification", "Notifications"},
	{"preset", "Presets"}, {"wallpaperPicker", "Wallpaper pickers"},
	{"sidebar", "Sidebars"}, {"osd", "On-screen displays"}, {"powerMenu", "Power menus"},
	{"clipboard", "Clipboard panels"}, {"recording", "Recording panels"}, {"overview", "Overviews"},
	{"polkit", "Authentication"}, {"cheatsheet", "Keybind guides"},
}

func Revision() string { return strings.TrimSpace(revision) }

func validPath(value string) bool {
	return value != "" && value != "." && !strings.ContainsAny(value, "\\:?#%") &&
		!strings.HasPrefix(value, "/") && path.Clean(value) == value &&
		!strings.HasPrefix(value, "../") && value != ".."
}

func digest(value string) bool {
	b, err := hex.DecodeString(value)
	return err == nil && len(b) == 32
}

var addressPattern = regexp.MustCompile(`\s*<[^>]*>`)

// UnmarshalJSON leaves out the address some manifests carry after the author,
// and an upstream a browser should not be handed.
func (r *Release) UnmarshalJSON(data []byte) error {
	type plain Release
	if err := json.Unmarshal(data, (*plain)(r)); err != nil {
		return err
	}
	r.Author = addressPattern.ReplaceAllString(r.Author, "")
	if u, err := url.Parse(r.Upstream); err != nil || u.Scheme != "https" || u.Host == "" {
		r.Upstream = ""
	}
	return nil
}

func Load() ([]Entry, error) {
	entries, err := Parse(registry)
	if err != nil {
		return nil, err
	}
	var galleries map[string]map[string][]string
	if err := json.Unmarshal(artworkRegistry, &galleries); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i := range entries {
		r := &entries[i].Release
		gallery, ok := galleries[r.ID]
		if !ok {
			continue
		}
		r.ArtworkByPart = gallery
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		for part, gallery := range r.ArtworkByPart {
			if _, ok := r.Parts[part]; part != "desktop" && !ok {
				return nil, fmt.Errorf("unknown artwork part %q in %s", part, r.ID)
			}
			if len(gallery) == 0 {
				return nil, fmt.Errorf("empty artwork gallery for %s:%s", r.ID, part)
			}
			for _, file := range gallery {
				if !validPath(file) || !strings.HasPrefix(file, "media/"+r.ID+"/") {
					return nil, fmt.Errorf("invalid artwork path %q in %s", file, r.ID)
				}
			}
		}
	}
	for id := range galleries {
		if !seen[id] {
			return nil, fmt.Errorf("artwork for unknown collection %q", id)
		}
	}
	fastfetch, err := ParseFastfetch(fastfetchRegistry)
	if err != nil {
		return nil, err
	}
	locks, err := ParseLockscreens(lockscreenRegistry)
	if err != nil {
		return nil, err
	}
	return append(append(entries, fastfetch...), locks...), nil
}

func ParseLockscreens(data []byte) ([]Entry, error) {
	var doc struct {
		Schema      int
		Lockscreens []Release
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Schema != 1 || len(doc.Lockscreens) == 0 {
		return nil, fmt.Errorf("invalid lockscreen catalogue")
	}
	seen := map[string]bool{}
	var entries []Entry
	for _, r := range doc.Lockscreens {
		if !validPath(r.ID) || strings.Contains(r.ID, "/") || r.Name == "" || r.Version == "" || r.Path != "lockscreens/"+r.ID || !validPath(r.Manifest) || !digest(r.ManifestSHA) || seen[r.ID] || len(r.Parts) > 0 || r.ID == "clockwork-orbital" {
			return nil, fmt.Errorf("invalid lockscreen release %q", r.ID)
		}
		seen[r.ID] = true
		entries = append(entries, Entry{Release: r, Category: "lockscreen", Name: r.Name})
	}
	return entries, nil
}

// ParseRices reads the looks people sent in. None ship with the app, so an
// empty list is fine.
func ParseRices(releases []Release) ([]Entry, error) {
	seen := map[string]bool{}
	var entries []Entry
	for _, r := range releases {
		if !validPath(r.ID) || strings.Contains(r.ID, "/") || r.Name == "" || r.Version == "" || r.Path != "rices/"+r.ID || !validPath(r.Manifest) || !digest(r.ManifestSHA) || seen[r.ID] || len(r.Parts) > 0 {
			return nil, fmt.Errorf("invalid rice %q", r.ID)
		}
		seen[r.ID] = true
		entries = append(entries, Entry{Release: r, Category: "rice", Name: r.Name})
	}
	return entries, nil
}

func ParseFastfetch(data []byte) ([]Entry, error) {
	var doc struct{ Fastfetch []Release }
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var entries []Entry
	for _, r := range doc.Fastfetch {
		if !validPath(r.ID) || strings.Contains(r.ID, "/") || r.Name == "" || r.Version == "" || r.Path != "fastfetch/"+r.ID || !validPath(r.Manifest) || !digest(r.ManifestSHA) || seen[r.ID] || len(r.Parts) > 0 {
			return nil, fmt.Errorf("invalid fastfetch release %q", r.ID)
		}
		seen[r.ID] = true
		entries = append(entries, Entry{Release: r, Category: "fastfetch", Name: r.Name})
	}
	return entries, nil
}

func Parse(data []byte) ([]Entry, error) {
	var doc struct {
		Subshells []Release `json:"subshells"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Subshells) == 0 {
		return nil, fmt.Errorf("empty desktop catalogue")
	}
	seen := map[string]bool{}
	var entries []Entry
	for _, r := range doc.Subshells {
		if !validPath(r.ID) || strings.Contains(r.ID, "/") || r.Name == "" || r.Version == "" ||
			r.Path != "subshells/"+r.ID || !validPath(r.Manifest) || !digest(r.ManifestSHA) || seen[r.ID] {
			return nil, fmt.Errorf("invalid or duplicate release %q", r.ID)
		}
		seen[r.ID] = true
		entries = append(entries, Entry{Release: r, Category: "subshells", Name: r.Name})
		keys := make([]string, 0, len(r.Parts))
		for key := range r.Parts {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !validPath(key) {
				return nil, fmt.Errorf("invalid part %q in %s", key, r.ID)
			}
			kind, _, _ := strings.Cut(key, "/")
			if kind == "desktop" || kind == "core" {
				continue
			}
			part := r.Parts[key]
			name := part.Name
			if name == "" {
				name = r.Name + " " + key
			}
			entries = append(entries, Entry{Release: r, Part: key, Category: kind, Name: name})
		}
	}
	return entries, nil
}

// LicenseURL is the licence file of the copy this entry installs.
func (e Entry) LicenseURL() string {
	base := e.Release.StoreBase
	if base == "" {
		base = "https://github.com/Ryoku-dev/ryostore-app/blob/main/content"
	}
	if !strings.HasPrefix(base, "https://") {
		return ""
	}
	return base + "/" + e.Release.Path + "/LICENSE"
}

func (e Entry) ProductCategory() string {
	if e.Category == "lockscreen" && e.Part == "" {
		return "lockscreens"
	}
	if e.Category == "fastfetch" {
		return "fastfetch"
	}
	if e.Category == "rice" {
		return "rices"
	}
	return "subshells"
}

func (e Entry) CreditID() string {
	if e.ProductCategory() == "lockscreens" {
		return "lockscreens:" + e.Release.ID
	}
	if e.Category == "fastfetch" {
		return "fastfetch:" + e.Release.ID
	}
	if e.Category == "rice" {
		return "rices:" + e.Release.ID
	}
	return "desktop:" + e.Release.ID
}

func (e Entry) ID() string {
	if e.ProductCategory() == "lockscreens" {
		return "lockscreens:" + e.Release.ID
	}
	if e.Category == "fastfetch" {
		return "fastfetch:" + e.Release.ID
	}
	if e.Category == "rice" {
		return "rices:" + e.Release.ID
	}
	return e.Release.ID + ":" + e.Part
}

func (e Entry) Artwork() []string {
	if e.Release.ArtworkByPart != nil {
		part := e.Part
		if part == "" {
			part = "desktop"
		}
		return e.Release.ArtworkByPart[part]
	}
	if e.Category == "colorscheme" || e.Category == "preset" {
		return nil
	}

	var urls []string
	seen := map[string]bool{}
	for _, name := range append([]string{e.Release.Preview}, e.Release.Screenshots...) {
		if !validPath(name) || seen[name] {
			continue
		}
		seen[name] = true
		urls = append(urls, path.Join(e.Release.Path, name))
	}
	return urls
}

func Filter(entries []Entry, category, query string) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Entry
	for _, e := range entries {
		if category != "" && e.Category != category {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name+" "+e.Release.Name+" "+e.Release.Summary+" "+e.Part), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// BrowseFilter keeps standalone bars and full subshells in their own storefront
// categories without discarding installable components or receipt identities.
func BrowseFilter(entries []Entry, category, query string) []Entry {
	results := Filter(entries, category, query)
	out := results[:0]
	for _, e := range results {
		switch e.Category {
		case "subshells":
			switch e.Release.ID {
			case "chroma", "dynamic-island", "karuma", "orbit", "qsbar", "ricelin":
				continue
			}
		case "bar":
			switch e.Release.ID {
			case "arcane", "end-4-pc", "glasspane", "gokko", "hakuspace", "ii-p3drovfx", "imi", "iris", "lumania", "minflair", "nomarchy", "oxta", "python", "tansu", "sukunabikona":
				continue
			}
		}
		out = append(out, e)
	}
	return out
}
