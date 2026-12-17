// Package installcounts holds the private, opt-in install log. Only the Store
// UI calls Sync. Recording an install never uses the network.
package installcounts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
)

const (
	retention = 7 * 24 * time.Hour
	logLimit  = 128
)

var itemPattern = regexp.MustCompile(`^(subshells|rices|fastfetch|lockscreens)/([a-z0-9]+(-[a-z0-9]+)*)$`)
var eventPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type report struct {
	Item  string `json:"item"`
	Event string `json:"event"`
}

type entry struct {
	Report report    `json:"report"`
	Queued time.Time `json:"queued"`
	After  time.Time `json:"send_after"`
	Status string    `json:"status"`
}

func validItem(item string) bool {
	if Product(item) {
		return true
	}
	match := itemPattern.FindStringSubmatch(item)
	return match != nil && len(match[2]) <= 128
}

func dir() string             { return filepath.Join(desktopcatalog.StoreStateRoot(), "install-counts") }
func file(name string) string { return filepath.Join(dir(), name) }
func LogPath() string         { return file("log.json") }

func read(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("unexpected install count file")
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}

func Enabled() bool {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return false
	}
	info, err := os.Lstat(dir())
	if err != nil || !info.IsDir() || !filepath.IsAbs(dir()) {
		return false
	}
	data, err := read(file("enabled"), 4)
	return err == nil && string(data) == "yes\n"
}

// The content helper and Store can run at once. Keep the lock local and
// short, never across a request. A busy log must not hold up an install.
func locked(fn func() error) error { return withLock(syscall.LOCK_NB, fn) }

func withLock(flags int, fn func() error) error {
	f, err := os.OpenFile(dir(), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|flags); err != nil {
		return err
	}
	return fn()
}

func save(path string, data []byte) error {
	f, err := os.CreateTemp(dir(), ".save-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func saveLog(items []entry) error {
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return save(LogPath(), append(b, '\n'))
}

func loadLog(now time.Time) ([]entry, error) {
	b, err := read(LogPath(), 128<<10)
	if err != nil {
		return nil, err
	}
	var items []entry
	if json.Unmarshal(b, &items) != nil || len(items) > logLimit {
		return nil, errors.New("invalid install log")
	}
	return slices.DeleteFunc(items, func(e entry) bool {
		return !validItem(e.Report.Item) || !eventPattern.MatchString(e.Report.Event) ||
			e.Queued.After(now) || now.Sub(e.Queued) >= retention ||
			e.After.Before(e.Queued.Add(time.Hour)) || e.After.After(e.Queued.Add(6*time.Hour))
	}), nil
}

func Record(category, id string) {
	item := category + "/" + id
	if !Enabled() || !validItem(item) {
		return
	}
	_ = locked(func() error {
		if !Enabled() {
			return nil
		}
		now := time.Now().UTC()
		items, err := loadLog(now)
		if err != nil {
			return err
		}
		var random [17]byte
		rand.Read(random[:])
		delay := time.Hour + time.Duration(random[16])*5*time.Hour/255
		if len(items) == logLimit {
			items = items[1:]
		}
		return saveLog(append(items, entry{
			Report: report{Item: item, Event: hex.EncodeToString(random[:16])},
			Queued: now, After: now.Add(delay), Status: "pending",
		}))
	})
}
