// Package team knows who is on the Ryoku team: the public members of the
// Ryoku-dev organisation on GitHub.
package team

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	members = "https://api.github.com/orgs/Ryoku-dev/public_members?per_page=100"
	maxSize = 256 << 10
	// Every is how often GitHub is asked again.
	Every = 24 * time.Hour
)

// List is the team's GitHub names in lower case.
type List map[string]bool

func (l List) Has(login string) bool { return l[strings.ToLower(strings.TrimSpace(login))] }

func of(logins ...string) List {
	l := List{}
	for _, login := range logins {
		l[strings.ToLower(login)] = true
	}
	return l
}

// Bundled is the team when this was built, for a computer that has not reached
// GitHub yet.
func Bundled() List {
	return of("aethctl", "dodo986", "feelyourwarmth", "neur0map", "Sipper1236", "Voyrox")
}

var loginPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

func parse(data []byte) (List, error) {
	var people []struct {
		Login string `json:"login"`
	}
	if len(data) > maxSize {
		return nil, errors.New("the answer is too large")
	}
	if err := json.Unmarshal(data, &people); err != nil {
		return nil, err
	}
	if len(people) == 0 {
		return nil, errors.New("nobody is on the team")
	}
	l := List{}
	for _, p := range people {
		if !loginPattern.MatchString(p.Login) {
			return nil, fmt.Errorf("%q is not a GitHub name", p.Login)
		}
		l[strings.ToLower(p.Login)] = true
	}
	return l, nil
}

func path() string {
	root, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "ryostore-app", "team.json")
}

// Saved is the last answer, or the bundled team, and whether it is too new to
// ask again.
func Saved() (List, bool) {
	info, err := os.Stat(path())
	if err != nil || info.Size() > maxSize {
		return Bundled(), false
	}
	data, err := os.ReadFile(path())
	if err != nil {
		return Bundled(), false
	}
	l, err := parse(data)
	if err != nil {
		return Bundled(), false
	}
	age := time.Since(info.ModTime())
	return l, age >= 0 && age < Every
}

// Fetch asks GitHub and keeps a good answer.
func Fetch(ctx context.Context) (List, error) { return fetch(ctx, members) }

func fetch(ctx context.Context, from string) (List, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Ryostore")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return nil, err
	}
	l, err := parse(data)
	if err != nil {
		return nil, err
	}
	if p := path(); p != "" && os.MkdirAll(filepath.Dir(p), 0o700) == nil {
		_ = os.WriteFile(p, data, 0o600)
	}
	return l, nil
}
