package desktopcatalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Ryoku-dev/ryostore-app/internal/contentfs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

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
	if e.Category == "rice" {
		return runContentHelper(ctx, "install-rice", e.Release.ID, e.Release.Version, e.Release.ManifestSHA)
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
	case "bar", "preset", "fastfetch", "rice",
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
	case "rice":
		return runCommand(ctx, "ryoku-hub", "rice", "apply", e.Release.ID)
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
	if r.Source != "" || r.Category == "barstyles" || r.Category == "rices" {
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

// stallLimit is how long a download may go without a byte before the install
// stops, so a dead connection does not hold the queue for the helper's own
// ten minute limit. Only downloads count: an apply can be quiet for long.
var stallLimit = 2 * time.Minute

var errStalled = errors.New("The download stopped moving. Check the connection and try again.")

func runCommand(ctx context.Context, name string, args ...string) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var stall *time.Timer
	defer func() {
		if stall != nil {
			stall.Stop()
		}
	}()
	tell, _ := ctx.Value(progressKey{}).(func(Progress))
	heard := func(p Progress) {
		switch {
		case p.Stage != "download":
			if stall != nil {
				stall.Stop()
			}
		case stall == nil:
			stall = time.AfterFunc(stallLimit, func() { stop(errStalled) })
		default:
			stall.Reset(stallLimit)
		}
		if tell != nil {
			tell(p)
		}
	}
	cmd := exec.CommandContext(ctx, name, args...)
	var out limitedOutput
	lines := &progressWriter{out: &out, tell: heard}
	cmd.Stdout, cmd.Stderr = lines, lines
	err := cmd.Run()
	lines.flush()
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		message := out.errorMessage()
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("%s", message)
	}
	return nil
}

type limitedOutput struct{ data []byte }

func (b *limitedOutput) Write(p []byte) (int, error) {
	const limit = 32768
	b.data = append(b.data, p...)
	if len(b.data) > limit {
		b.data = append([]byte(nil), b.data[len(b.data)-limit:]...)
	}
	return len(p), nil
}
func (b *limitedOutput) errorMessage() string {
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
