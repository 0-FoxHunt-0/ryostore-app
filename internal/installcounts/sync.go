package installcounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const endpoint = "https://ryoku.dev/api/telemetry"
const totalsLimit = 256 << 10

var client = &http.Client{
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// No install ever waits for this. Cancelling consent also cancels a current
// sync, including its response, even if consent is immediately granted again.
var sending sync.Mutex
var consent struct {
	sync.Mutex
	cancel context.CancelFunc
}

func SetEnabled(on bool) error {
	if on && os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return errors.New("reporting unavailable in preview")
	}
	consent.Lock()
	defer consent.Unlock()
	if !filepath.IsAbs(dir()) {
		return errors.New("missing state directory")
	}
	if on {
		if err := os.MkdirAll(dir(), 0700); err != nil {
			return err
		}
	} else if consent.cancel != nil {
		consent.cancel()
	}
	// Preference changes wait for a local writer to finish. Installers only try the lock.
	err := withLock(0, func() error {
		if on && Enabled() {
			return nil
		}
		for _, name := range []string{"enabled", "log.json", "totals.json"} {
			if err := os.Remove(file(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if !on {
			return nil
		}
		if err := saveLog([]entry{}); err != nil {
			return err
		}
		return save(file("enabled"), []byte("yes\n"))
	})
	if !on && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func parseTotals(data []byte) (map[string]int64, error) {
	var totals map[string]int64
	if len(data) > totalsLimit || json.Unmarshal(data, &totals) != nil || totals == nil {
		return nil, errors.New("invalid install totals")
	}
	for key, n := range totals {
		if !validTotal(key) || n < 5 || n%5 != 0 {
			return nil, errors.New("invalid install total")
		}
	}
	return totals, nil
}

// Available never opens a network connection.
func Available() map[string]int64 {
	if !Enabled() {
		return nil
	}
	data, err := read(file("totals.json"), totalsLimit)
	if err != nil {
		return nil
	}
	totals, _ := parseTotals(data)
	return totals
}

func request(ctx context.Context, method string, body []byte) (*http.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Ryostore")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	return client.Do(req)
}

// Deliver at most one report per wake. A timeout keeps its one-use code
// unchanged so a retry cannot increment the counter twice.
func deliver(ctx context.Context, now time.Time) error {
	var next report
	err := locked(func() error {
		if !Enabled() || ctx.Err() != nil {
			return context.Canceled
		}
		items, err := loadLog(now)
		if err != nil {
			return err
		}
		for _, e := range items {
			if e.Status == "pending" && !now.Before(e.After) {
				next = e.Report
				break
			}
		}
		return saveLog(items)
	})
	if err != nil || next.Item == "" {
		return err
	}
	body, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if !Enabled() {
		return context.Canceled
	}
	resp, err := request(ctx, http.MethodPost, body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	status := "sent"
	switch resp.StatusCode {
	case http.StatusNoContent:
	case http.StatusBadRequest:
		status = "rejected"
	default:
		return errors.New("install report postponed")
	}
	return locked(func() error {
		if !Enabled() || ctx.Err() != nil {
			return context.Canceled
		}
		items, err := loadLog(time.Now().UTC())
		if err != nil {
			return err
		}
		for i, e := range items {
			if e.Report == next {
				items[i].Status = status
				return saveLog(items)
			}
		}
		return nil
	})
}

func refresh(ctx context.Context, previous map[string]int64) (map[string]int64, error) {
	path := file("totals.json")
	if info, err := os.Stat(path); err == nil && previous != nil && time.Since(info.ModTime()) < 12*time.Hour {
		return previous, nil
	}
	if !Enabled() {
		return nil, context.Canceled
	}
	resp, err := request(ctx, http.MethodGet, nil)
	if err != nil {
		return previous, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return previous, errors.New("install totals unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, totalsLimit+1))
	if err != nil {
		return previous, err
	}
	totals, err := parseTotals(data)
	if err != nil {
		return previous, err
	}
	return totals, locked(func() error {
		if !Enabled() || ctx.Err() != nil {
			return context.Canceled
		}
		return save(path, data)
	})
}

func Sync(ctx context.Context) (map[string]int64, error) {
	if !sending.TryLock() {
		return Available(), nil
	}
	defer sending.Unlock()
	consent.Lock()
	if !Enabled() {
		consent.Unlock()
		return nil, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	consent.cancel = cancel
	consent.Unlock()
	defer func() {
		cancel()
		consent.Lock()
		consent.cancel = nil
		consent.Unlock()
	}()
	postErr := deliver(ctx, time.Now().UTC())
	if ctx.Err() != nil || !Enabled() {
		return nil, context.Canceled
	}
	totals, getErr := refresh(ctx, Available())
	if ctx.Err() != nil || !Enabled() {
		return nil, context.Canceled
	}
	return totals, errors.Join(postErr, getErr)
}
