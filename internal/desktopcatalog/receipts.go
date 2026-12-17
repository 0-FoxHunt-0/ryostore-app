package desktopcatalog

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

type Receipt struct {
	Source    string                     `json:"source"`
	Category  string                     `json:"category"`
	ID        string                     `json:"id"`
	Name      string                     `json:"name"`
	Version   string                     `json:"version"`
	Parts     []string                   `json:"parts"`
	PartFiles map[string]json.RawMessage `json:"partFiles"`
}

func StoreStateRoot() string {
	root := os.Getenv("XDG_STATE_HOME")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(root, "ryoku", "store")
}

func ReadReceipts(root string) ([]Receipt, []string) {
	var receipts []Receipt
	var problems []string
	roots := map[string]string{"": root}
	sources, err := os.ReadDir(filepath.Join(root, "sources"))
	if err != nil && !os.IsNotExist(err) {
		problems = append(problems, err.Error())
	}
	for _, s := range sources {
		if s.IsDir() && validPath(s.Name()) {
			roots[s.Name()] = filepath.Join(root, "sources", s.Name())
		}
	}
	for source, dir := range roots {
		for _, category := range []string{"subshells", "barstyles", "fastfetch", "lockscreens", "rices"} {
			files, err := os.ReadDir(filepath.Join(dir, category))
			if err != nil && !os.IsNotExist(err) {
				problems = append(problems, err.Error())
			}
			for _, file := range files {
				if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
					continue
				}
				id := strings.TrimSuffix(file.Name(), ".json")
				name := filepath.Join(dir, category, file.Name())
				info, err := file.Info()
				if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
					problems = append(problems, fmt.Sprintf("%s: unreadable receipt", id))
					continue
				}
				f, err := os.Open(name)
				if err != nil {
					problems = append(problems, err.Error())
					continue
				}
				var r Receipt
				decoder := json.NewDecoder(io.LimitReader(f, (32<<20)+1))
				err = decoder.Decode(&r)
				if err == nil {
					var extra any
					if decoder.Decode(&extra) != io.EOF {
						err = fmt.Errorf("trailing receipt data")
					}
				}
				f.Close()
				if source == "" {
					r.Source = storeorigin.ReceiptSource(r.Source)
				}
				if err != nil || r.Source != source || r.Category != category || r.ID != id || r.Version == "" || !validPath(id) {
					problems = append(problems, fmt.Sprintf("%s/%s: invalid receipt identity or content", category, id))
					continue
				}
				receipts = append(receipts, r)
			}
		}
	}
	sort.Slice(receipts, func(i, j int) bool {
		a, b := receipts[i], receipts[j]
		return a.ID+":"+a.Source+":"+a.Category < b.ID+":"+b.Source+":"+b.Category
	})
	sort.Strings(problems)
	return receipts, problems
}

func (r Receipt) Holds(e Entry) bool {
	if r.ID != e.Release.ID || (r.Category != e.ProductCategory() && !(r.Category == "barstyles" && e.ProductCategory() == "subshells")) {
		return false
	}
	if e.Part == "" {
		return true
	}
	if r.Category == "barstyles" {
		return e.Part == "bar"
	}
	if r.Parts != nil {
		for _, p := range r.Parts {
			if p == e.Part {
				return true
			}
		}
		return false
	}
	_, known := r.PartFiles[e.Part]
	return known
}

// HoldsAll is Holds for the entry in full: a desktop of which only some parts
// are installed is not.
func (r Receipt) HoldsAll(e Entry) bool {
	if !r.Holds(e) {
		return false
	}
	if e.Part != "" || e.ProductCategory() != "subshells" || e.Release.Metadata.ComponentsOnly {
		return true
	}
	return r.Category == "subshells" && (r.Parts == nil || slices.Contains(r.Parts, "desktop"))
}

func (r Receipt) Label() string {
	label := "Installed " + r.Version
	if r.Source != "" {
		label += " · " + r.Source
	}
	if r.Category == "barstyles" {
		label += " · Legacy bar"
	}
	return label
}
