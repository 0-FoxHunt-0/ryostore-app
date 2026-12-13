package desktopcatalog

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/contentfs"
)

// InstallProgress is one RYOSTORE-PROGRESS line from ryostore-content.
type InstallProgress struct {
	Stage string
	Done  int64
	Total int64
}

type installProgressKey struct{}

// WithInstallProgress attaches a callback invoked for each helper progress line.
func WithInstallProgress(ctx context.Context, fn func(InstallProgress)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, installProgressKey{}, fn)
}

func installProgressFrom(ctx context.Context) func(InstallProgress) {
	if ctx == nil {
		return nil
	}
	fn, _ := ctx.Value(installProgressKey{}).(func(InstallProgress))
	return fn
}

// StallTimeout is how long an install may run with no progress before cancel.
// Tests may shorten it.
var StallTimeout = 60 * time.Second

// WithInstallStallCancel cancels ctx when no progress arrives for StallTimeout.
// Call the returned bump() from progress callbacks (and once at start).
func WithInstallStallCancel(parent context.Context) (ctx context.Context, cancel context.CancelFunc, bump func()) {
	ctx, cancel = context.WithCancel(parent)
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	bump = func() { last.Store(time.Now().UnixNano()) }
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if time.Since(time.Unix(0, last.Load())) > StallTimeout {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel, bump
}

func ContentRoot() (string, error) {
	if root := os.Getenv("RYOSTORE_CONTENT_ROOT"); root != "" {
		return verifyContentRoot(root)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return contentRootForExecutable(exe)
}

func contentRootForExecutable(exe string) (string, error) {
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	for _, candidate := range []string{resolved, exe} {
		for _, rel := range []string{"../share/ryostore", "../content"} {
			if root, err := verifyContentRoot(filepath.Join(filepath.Dir(candidate), rel)); err == nil {
				return root, nil
			}
		}
	}
	return "", fmt.Errorf("Ryostore content is not installed alongside the executable. Reinstall Ryostore using its package.")
}

func verifyContentRoot(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("invalid content directory")
	}
	data, err := os.ReadFile(filepath.Join(root, "subshells", "registry.json"))
	if err != nil {
		return "", fmt.Errorf("Ryostore content is unavailable: %w", err)
	}
	if !bytes.Equal(data, registry) {
		return "", fmt.Errorf("Ryostore catalogue and content versions differ")
	}
	for _, category := range []struct {
		name     string
		registry []byte
	}{{"fastfetch", fastfetchRegistry}, {"lockscreens", lockscreenRegistry}} {
		data, err := os.ReadFile(filepath.Join(root, category.name, "registry.json"))
		if err != nil || !bytes.Equal(data, category.registry) {
			return "", fmt.Errorf("%s catalogue and content versions differ", category.name)
		}
	}
	return root, nil
}

func ArtworkPath(rel string) (string, error) {
	if !validPath(rel) {
		return "", fmt.Errorf("invalid media path")
	}
	root, err := ContentRoot()
	if err != nil {
		return "", err
	}
	return contentfs.Resolve(root, rel)
}

func InstallParts(e Entry) ([]string, error) {
	if e.ProductCategory() != "subshells" {
		return nil, nil
	}
	if e.Part != "" {
		if _, ok := e.Release.Parts[e.Part]; !ok {
			return nil, fmt.Errorf("unknown component")
		}
		return []string{e.Part}, nil
	}
	if !e.Release.Metadata.ComponentsOnly {
		if _, ok := e.Release.Parts["desktop"]; ok {
			return []string{"desktop"}, nil
		}
		return nil, nil
	}
	var parts []string
	for key := range e.Release.Parts {
		if key != "desktop" && key != "core" {
			parts = append(parts, key)
		}
	}
	sort.Strings(parts)
	if len(parts) == 0 {
		return nil, fmt.Errorf("collection has no installable components")
	}
	return parts, nil
}

func Install(ctx context.Context, e Entry) error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("Installation is disabled in the isolated preview. Open the normal Ryostore build to install.")
	}
	if e.Release.DownloadPaused {
		return fmt.Errorf("Downloads paused: %s", e.Release.DownloadPauseReason)
	}
	root, err := ContentRoot()
	if err != nil {
		return err
	}
	parts, err := InstallParts(e)
	if err != nil {
		return err
	}
	if e.Release.StoreBase != "" && e.ProductCategory() == "subshells" {
		args := []string{"install-store", e.Release.ID, e.Release.Version, e.Release.ManifestSHA}
		return runContentHelper(ctx, append(args, parts...)...)
	}
	command := "install"
	if e.Category == "fastfetch" {
		command = "install-fastfetch"
		data, err := os.ReadFile(filepath.Join(root, "fastfetch", "registry.json"))
		if err != nil || !bytes.Equal(data, fastfetchRegistry) {
			return fmt.Errorf("Fastfetch catalogue and content versions differ")
		}
	}
	if e.ProductCategory() == "lockscreens" {
		command = "install-lockscreen"
	}
	args := []string{command, root, e.Release.ID, e.Release.Version, e.Release.ManifestSHA}
	args = append(args, parts...)
	return runContentHelper(ctx, args...)
}

// CanApply reports whether the desktop entry can be activated on the live Ryoku session.
func CanApply(e Entry) bool {
	switch e.Category {
	case "subshells":
		return e.Part == ""
	case "bar", "preset", "fastfetch",
		"dock", "launcher", "osd", "notification", "sidebar",
		"clipboard", "wallpaperPicker", "cheatsheet", "overview",
		"powerMenu", "recording", "polkit", "lockscreen":
		return true
	default:
		return false
	}
}

// CanRemove reports whether an installed receipt entry can be removed individually.
func CanRemove(e Entry, receipts []Receipt) bool {
	r, ok := matchingReceipt(e, receipts)
	if !ok {
		return false
	}
	if e.Part != "" && r.Category == "subshells" && r.Parts == nil {
		return false
	}
	return true
}

// Apply activates an installed desktop entry on the live Ryoku desktop.
func Apply(ctx context.Context, e Entry, receipts []Receipt) error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("Applying desktop items is disabled in the isolated preview.")
	}
	r, ok := matchingReceipt(e, receipts)
	if !ok {
		return fmt.Errorf("%s is not installed", e.Name)
	}
	if e.ProductCategory() == "lockscreens" {
		if r.Source != "" {
			return fmt.Errorf("Apply this lockscreen from Ryoku Settings")
		}
		return runCommand(ctx, "ryoku-hub", "lock", "set", e.Release.ID)
	}
	switch e.Category {
	case "subshells":
		if e.Release.Metadata.ComponentsOnly {
			return runCommand(ctx, "ryoku-shell", "barstyle", e.Release.ID)
		}
		if r.Parts != nil {
			if r.Source == "" {
				if err := Install(ctx, e); err != nil {
					return err
				}
			} else {
				if err := runCommand(ctx, "ryostore", "install", "subshells", e.Release.ID, "--source", r.Source, "--part", "desktop"); err != nil {
					return err
				}
			}
		}
		return runCommand(ctx, "ryoku-shell", "shells", "apply", e.Release.ID)
	case "bar":
		return runCommand(ctx, "ryoku-shell", "barstyle", e.Release.ID)
	case "preset":
		presetID := strings.TrimPrefix(e.Part, "preset/")
		if presetID == "" {
			return fmt.Errorf("invalid preset entry")
		}
		return runCommand(ctx, "ryoku-shell", "shells", "apply", e.Release.ID, presetID)
	case "fastfetch":
		root, err := ContentRoot()
		if err != nil {
			return err
		}
		return runContentHelper(ctx, "apply-fastfetch", root, e.Release.ID)
	default:
		if !CanApply(e) {
			return fmt.Errorf("%s cannot be applied directly", e.Name)
		}
		compID := strings.TrimPrefix(e.Part, e.Category+"/")
		if compID == "" || compID == e.Part {
			return fmt.Errorf("invalid component entry %q", e.Part)
		}
		root, err := ContentRoot()
		if err != nil {
			return err
		}
		if err := runContentHelper(ctx, "apply-part", root, e.Category, compID); err != nil {
			return err
		}
		return runCommand(ctx, "ryoku-shell", "shells", "commit")
	}
}

// Remove uninstalls an installed desktop entry or split-installed component.
func Remove(ctx context.Context, e Entry, receipts []Receipt) error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("Removing desktop items is disabled in the isolated preview.")
	}
	r, ok := matchingReceipt(e, receipts)
	if !ok {
		return fmt.Errorf("%s is not installed", e.Name)
	}
	if !CanRemove(e, receipts) {
		return fmt.Errorf("remove the full %s subshell instead of a single component", e.Release.Name)
	}
	if r.Source != "" || r.Category == "barstyles" {
		args := []string{"remove", r.Category, r.ID}
		if r.Source != "" {
			args = append(args, "--source", r.Source)
		}
		if e.Part != "" && r.Parts != nil {
			args = append(args, "--part", e.Part)
		}
		return runCommand(ctx, "ryostore", args...)
	}
	root, err := ContentRoot()
	if err != nil {
		return err
	}
	if e.Category == "fastfetch" {
		return runContentHelper(ctx, "remove-fastfetch", root, e.Release.ID)
	}
	if e.ProductCategory() == "lockscreens" {
		return runContentHelper(ctx, "remove-lockscreen", root, e.Release.ID)
	}
	args := []string{"remove", root, e.Release.ID}
	if e.Part != "" {
		args = append(args, e.Part)
	}
	return runContentHelper(ctx, args...)
}

func matchingReceipt(e Entry, receipts []Receipt) (Receipt, bool) {
	var fallback Receipt
	var found bool
	for _, r := range receipts {
		if !r.Holds(e) {
			continue
		}
		if r.Source == "" {
			return r, true
		}
		if !found {
			fallback = r
			found = true
		}
	}
	return fallback, found
}

func contentHelperPath() (string, error) {
	if helper := os.Getenv("RYOSTORE_CONTENT_HELPER"); helper != "" {
		if !filepath.IsAbs(helper) {
			return "", fmt.Errorf("invalid content installer path")
		}
		return helper, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	helper := filepath.Join(filepath.Dir(exe), "ryostore-content")
	if !filepath.IsAbs(helper) {
		return "", fmt.Errorf("invalid content installer path")
	}
	return helper, nil
}

func runContentHelper(ctx context.Context, args ...string) error {
	helper, err := contentHelperPath()
	if err != nil {
		return err
	}
	return runCommand(ctx, helper, args...)
}

func runCommand(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var out limitedOutput
	onProgress := installProgressFrom(ctx)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		drainHelperOutput(stdout, &out, onProgress)
	}()
	go func() {
		defer wg.Done()
		drainHelperOutput(stderr, &out, onProgress)
	}()
	wg.Wait()
	if err := cmd.Wait(); err != nil {
		if ctx.Err() == context.Canceled {
			message := out.errorMessage()
			if message == "" {
				return fmt.Errorf("Download stalled: no progress for %s", StallTimeout)
			}
			return fmt.Errorf("%s", message)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := out.errorMessage()
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("%s", message)
	}
	return nil
}

func drainHelperOutput(r io.Reader, out *limitedOutput, onProgress func(InstallProgress)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if prog, ok := parseProgressLine(line); ok {
			if onProgress != nil {
				onProgress(prog)
			}
			continue
		}
		_, _ = out.Write(append([]byte(line), '\n'))
	}
}

func parseProgressLine(line string) (InstallProgress, bool) {
	line = strings.TrimSpace(line)
	const prefix = "RYOSTORE-PROGRESS "
	if !strings.HasPrefix(line, prefix) {
		return InstallProgress{}, false
	}
	fields := strings.Fields(strings.TrimPrefix(line, prefix))
	if len(fields) != 3 {
		return InstallProgress{}, false
	}
	done, err1 := strconv.ParseInt(fields[1], 10, 64)
	total, err2 := strconv.ParseInt(fields[2], 10, 64)
	if err1 != nil || err2 != nil {
		return InstallProgress{}, false
	}
	switch fields[0] {
	case "download", "extract", "verify", "apply":
	default:
		return InstallProgress{}, false
	}
	return InstallProgress{Stage: fields[0], Done: done, Total: total}, true
}

type limitedOutput struct {
	mu   sync.Mutex
	data []byte
}

func (b *limitedOutput) Write(p []byte) (int, error) {
	const limit = 32768
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if len(b.data) > limit {
		b.data = append([]byte(nil), b.data[len(b.data)-limit:]...)
	}
	return len(p), nil
}
func (b *limitedOutput) errorMessage() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(b.data)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || json.Valid([]byte(line)) {
			continue
		}
		if msg, ok := strings.CutPrefix(line, "ryostore:"); ok {
			return strings.TrimSpace(msg)
		}
		return line
	}
	return ""
}
