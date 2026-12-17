package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const repo = "Ryoku-dev/ryostore-app"
const interval = 30 * time.Minute
const maxArchive = 512 << 20
const maxExpanded = 1024 << 20

var shaPattern = regexp.MustCompile("^[a-f0-9]{40}$")
var digestPattern = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

// UnstableBranch publishes prereleases. A store built from it follows it.
const UnstableBranch = "unstable-dev"

type Config struct {
	Revision, Mode, Edition, Base string
	// Branch is the one this build came from, main when empty.
	Branch string
	Root   string
}

type generation struct {
	Revision string `json:"revision"`
	Base     string `json:"base"`
	Mode     string `json:"mode"`
	Edition  string `json:"edition"`
}

type status struct {
	Checked    time.Time `json:"checked"`
	Attempted  time.Time `json:"attempted,omitempty"`
	RetryAfter time.Time `json:"retryAfter,omitempty"`
	Base       string    `json:"base"`
	Message    string    `json:"message"`
}

type release struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"assets"`
}

var current Config
var session = context.Background()
var stopSession = func() {}
var checkMu sync.Mutex
var client = &http.Client{Timeout: 45 * time.Second}
var apiBase = "https://api.github.com/repos/" + repo

func Init(ctx context.Context, revision, mode, branch string) Config {
	session, stopSession = context.WithCancel(ctx)
	root := os.Getenv("XDG_DATA_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			root = filepath.Join(home, ".local", "share")
		}
	}
	edition := os.Getenv("RYOSTORE_APP_EDITION")
	if edition != "hyperion" {
		edition = "default"
	}
	base := revision
	if value := os.Getenv("RYOSTORE_UPDATE_BASE"); shaPattern.MatchString(value) {
		base = value
	}
	// What the store starts must not inherit it: a store opened from there after
	// the system package changed would refuse every update.
	_ = os.Unsetenv("RYOSTORE_UPDATE_BASE")
	current = Config{Revision: revision, Mode: mode, Edition: edition, Base: base, Branch: branch}
	if filepath.IsAbs(root) {
		current.Root = filepath.Join(root, "ryostore-updates", mode+"-"+edition)
	}
	return current
}

func (c Config) usable() bool {
	return runtime.GOOS == "linux" && os.Geteuid() != 0 && c.Root != "" && shaPattern.MatchString(c.Revision) &&
		(c.Mode == "nix" || (c.Mode == "native" && runtime.GOARCH == "amd64")) &&
		os.Getenv("RYOSTORE_APP_PREVIEW") != "1" && os.Getenv("RYOSTORE_NO_UPDATE") != "1"
}

func Available() bool { return current.usable() }
func Automatic() bool {
	if !Available() {
		return false
	}
	_, err := os.Stat(filepath.Join(current.Root, "disabled"))
	return errors.Is(err, os.ErrNotExist)
}
func SetAutomatic(enabled bool) error {
	if !Available() {
		return fmt.Errorf("Updates unavailable in this build")
	}
	if err := os.MkdirAll(current.Root, 0700); err != nil {
		return err
	}
	path := filepath.Join(current.Root, "disabled")
	if enabled {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.WriteFile(path, nil, 0600)
}

func Revision() string { return current.Revision }

const upToDate = "Latest tested Ryostore build installed."

// reopen ends the message about a prepared update. A saved one is out of date
// once the store has reopened, so only current.json decides whether to say it.
const reopen = " ready. Reopen Ryostore to use it."

func Message() string {
	if !Available() {
		return "Automatic updates are unavailable in development or preview builds."
	}
	g, ok := current.active()
	if ok && g.Revision != current.Revision {
		if executablePresent(current.executable(g.Revision)) {
			return "Update " + g.Revision[:8] + reopen
		}
		return "Saved update is missing its executable. Check for updates to repair it."
	}
	var s status
	if readJSON(filepath.Join(current.Root, "status.json"), &s) == nil && s.Base == current.Base && s.Message != "" {
		if !strings.HasSuffix(s.Message, reopen) {
			return s.Message
		}
		if ok {
			return upToDate
		}
		if shaPattern.MatchString(g.Revision) {
			return "Update " + g.Revision[:8] + " could not start, so this build was kept. Waiting for a newer one."
		}
	}
	return "Checks main for tested updates every 30 minutes while Ryostore is open."
}

func LastChecked() time.Time {
	var s status
	if !Available() || readJSON(filepath.Join(current.Root, "status.json"), &s) != nil || s.Base != current.Base {
		return time.Time{}
	}
	if !s.Attempted.IsZero() {
		return s.Attempted
	}
	return s.Checked
}

func readJSON(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(v)
}

func writeJSON(path string, v any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".update-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (c Config) active() (generation, bool) {
	var g generation
	err := readJSON(filepath.Join(c.Root, "current.json"), &g)
	valid := err == nil && shaPattern.MatchString(g.Revision) && g.Base == c.Base && g.Mode == c.Mode && g.Edition == c.Edition
	if valid {
		if _, err := os.Stat(filepath.Join(c.Root, "rejected-"+g.Revision)); err == nil {
			valid = false
		}
	}
	return g, valid
}

func (c Config) directory(revision string) string {
	return filepath.Join(c.Root, "generations", c.Mode+"-"+c.Edition+"-"+revision)
}

func (c Config) generationLock(revision string, exclusive bool) (*os.File, error) {
	dir := filepath.Join(c.Root, "locks")
	if !shaPattern.MatchString(revision) {
		return nil, fmt.Errorf("invalid generation")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, revision), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	mode := syscall.LOCK_SH
	if exclusive {
		mode = syscall.LOCK_EX
	}
	if err := syscall.Flock(int(f.Fd()), mode|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (c Config) prune(keep ...string) {
	entries, err := os.ReadDir(filepath.Join(c.Root, "generations"))
	if err != nil {
		return
	}
	prefix := c.Mode + "-" + c.Edition + "-"
	for _, entry := range entries {
		rev, ok := strings.CutPrefix(entry.Name(), prefix)
		if !entry.IsDir() || !ok || !shaPattern.MatchString(rev) {
			continue
		}
		retained := false
		for _, value := range keep {
			if value == rev {
				retained = true
				break
			}
		}
		if retained {
			continue
		}
		lock, err := c.generationLock(rev, true)
		if err != nil {
			continue
		}
		_ = os.RemoveAll(c.directory(rev))
		lock.Close()
	}
}

func (c Config) executable(revision string) string {
	dir := c.directory(revision)
	if c.Mode == "nix" {
		dir = filepath.Join(dir, "package")
	}
	return filepath.Join(dir, "bin", "ryostore-app")
}

func launchEnvironment(base string) []string {
	var env []string
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		if key == "RYOSTORE_CONTENT_ROOT" || key == "RYOSTORE_CONTENT_HELPER" || key == "RYOSTORE_UPDATE_BASE" {
			continue
		}
		env = append(env, v)
	}
	return append(env, "RYOSTORE_UPDATE_BASE="+base)
}

// Launch only a complete generation belonging to this system package. A new
// system package supersedes the user-local generation instead of downgrading it.
func (c Config) Launch(args []string) bool {
	if !c.usable() || c.Base != c.Revision {
		return false
	}
	g, ok := c.active()
	if !ok || g.Revision == c.Revision {
		return false
	}
	lock, err := c.generationLock(g.Revision, false)
	if err != nil {
		return false
	}
	defer lock.Close()
	exe := c.executable(g.Revision)
	if !executablePresent(exe) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = probe(ctx, exe, g.Revision, c.Base)
	cancel()
	if err != nil {
		_ = os.WriteFile(filepath.Join(c.Root, "rejected-"+g.Revision), nil, 0600)
		return false
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = launchEnvironment(c.Base)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	started := time.Now()
	if err := cmd.Run(); err != nil {
		if time.Since(started) < 10*time.Second {
			// Keep the package usable if the new binary cannot start.
			_ = os.WriteFile(filepath.Join(c.Root, "rejected-"+g.Revision), nil, 0600)
			return false
		}
	}
	return true
}

func executablePresent(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

func commandFailure(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		detail := strings.TrimSpace(string(exit.Stderr))
		if len(detail) > 800 {
			detail = strings.ToValidUTF8(detail[len(detail)-800:], "")
		}
		if detail != "" {
			return fmt.Errorf("%w: %s", err, detail)
		}
	}
	return err
}

func probe(ctx context.Context, exe, revision, base string) error {
	cmd := exec.CommandContext(ctx, exe, "--verify-update")
	cmd.Env = launchEnvironment(base)
	out, err := cmd.Output()
	if err != nil {
		return commandFailure(err)
	}
	if strings.TrimSpace(string(out)) != revision {
		return fmt.Errorf("update revision does not match")
	}
	return nil
}

func Start() {
	if !Available() {
		return
	}
	ctx := session
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if Automatic() {
				_ = current.check(ctx, false)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func Stop() {
	stopSession()
	done := make(chan struct{})
	go func() { checkMu.Lock(); checkMu.Unlock(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func CheckNow() error { return current.check(session, true) }

type rateLimitError struct {
	until time.Time
}

func (e *rateLimitError) Error() string {
	return "GitHub API rate limit reached. Retry after " + e.until.Local().Format("15:04 MST, 2 Jan")
}

func rateLimitDeadline(h http.Header, now time.Time) time.Time {
	var until time.Time
	if value := h.Get("Retry-After"); value != "" {
		if seconds, err := strconv.ParseInt(value, 10, 32); err == nil && seconds >= 0 {
			until = now.Add(time.Duration(seconds) * time.Second)
		} else if date, err := http.ParseTime(value); err == nil {
			until = date
		}
	}
	if h.Get("X-RateLimit-Remaining") == "0" {
		if seconds, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			if reset := time.Unix(seconds, 0); reset.After(until) {
				until = reset
			}
		}
	}
	if !until.After(now) {
		until = now.Add(interval)
	}
	return until.Add(time.Second)
}

func getJSON(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Ryostore-updater")
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusTooManyRequests || (response.StatusCode == http.StatusForbidden &&
			(response.Header.Get("X-RateLimit-Remaining") == "0" || response.Header.Get("Retry-After") != "")) {
			return &rateLimitError{until: rateLimitDeadline(response.Header, time.Now())}
		}
		return fmt.Errorf("GitHub returned HTTP %d for %s", response.StatusCode, path)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(v)
}

func ahead(ctx context.Context, base, head string) (bool, error) {
	if base == head {
		return false, nil
	}
	if !shaPattern.MatchString(base) || !shaPattern.MatchString(head) {
		return false, fmt.Errorf("invalid revision")
	}
	var result struct {
		Status string `json:"status"`
	}
	err := getJSON(ctx, "/compare/"+base+"..."+head, &result)
	return result.Status == "ahead", err
}

// channelBranch is the branch this machine's Ryoku channel follows, so one
// build can move from unstable-dev to main when the train promotes it. Empty
// off Ryoku or on a desktop too old to answer; a variable so tests pick it.
var channelBranch = sync.OnceValue(readChannelBranch)

func readChannelBranch() string {
	out, err := exec.Command("ryoku", "channel", "--json").Output()
	var channel struct {
		Channel string `json:"channel"`
		Stable  bool   `json:"stable"`
	}
	if err != nil || json.Unmarshal(out, &channel) != nil || channel.Channel == "" {
		return ""
	}
	if channel.Stable {
		return "main"
	}
	return UnstableBranch
}

// branch is the machine's channel when it has one, else the branch the build
// was made from.
func (c Config) branch() string {
	if branch := channelBranch(); branch != "" {
		return branch
	}
	if c.Branch == UnstableBranch {
		return UnstableBranch
	}
	return "main"
}

// newest is the release a branch published last: GitHub's latest for main, the
// first prerelease of the list for the unstable branch. Main promotes an
// unstable prerelease in place, so a published release listed above that
// prerelease wins when it descends from it; a main-only build does not.
func newest(ctx context.Context, branch string) (release, string, error) {
	var list []release
	if branch == UnstableBranch {
		if err := getJSON(ctx, "/releases?per_page=30", &list); err != nil {
			return release{}, "", err
		}
	} else {
		var latest release
		if err := getJSON(ctx, "/releases/latest", &latest); err != nil {
			return release{}, "", err
		}
		list = []release{latest}
	}
	var published []release
	for _, r := range list {
		rev, ok := strings.CutPrefix(r.Tag, "ryostore-")
		if !ok || !shaPattern.MatchString(rev) || r.Draft {
			continue
		}
		if r.Prerelease != (branch == UnstableBranch) {
			if branch == UnstableBranch {
				published = append(published, r)
			}
			continue
		}
		for _, p := range published {
			promoted := strings.TrimPrefix(p.Tag, "ryostore-")
			if newer, err := ahead(ctx, rev, promoted); err != nil {
				return release{}, "", err
			} else if newer {
				return p, promoted, nil
			}
		}
		return r, rev, nil
	}
	if len(published) > 0 {
		return published[0], strings.TrimPrefix(published[0].Tag, "ryostore-"), nil
	}
	return release{}, "", fmt.Errorf("No tested Ryostore update published")
}

func (c Config) check(ctx context.Context, force bool) (err error) {
	if !c.usable() {
		return fmt.Errorf("Updater unavailable")
	}
	if !checkMu.TryLock() {
		return fmt.Errorf("Update check already running")
	}
	defer checkMu.Unlock()
	if err = os.MkdirAll(c.Root, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(c.Root, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("Update check already running")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	path := filepath.Join(c.Root, "status.json")
	var previous status
	_ = readJSON(path, &previous)
	if previous.Base == c.Base {
		if time.Now().Before(previous.RetryAfter) {
			if force {
				return &rateLimitError{until: previous.RetryAfter}
			}
			return nil
		}
		if !force && (time.Since(previous.Checked) < interval ||
			(!previous.Attempted.IsZero() && time.Since(previous.Attempted) < interval)) {
			return nil
		}
	}
	message := upToDate
	_ = writeJSON(path, status{Base: c.Base, Attempted: time.Now(), Message: "Checking for updates…"})
	defer func() {
		if err != nil {
			message = "Update not installed: " + err.Error()
		}
		checked := time.Now()
		if err != nil {
			checked = time.Time{}
		}
		next := status{Base: c.Base, Checked: checked, Attempted: time.Now(), Message: message}
		var limited *rateLimitError
		if errors.As(err, &limited) {
			next.RetryAfter = limited.until
		}
		_ = writeJSON(path, next)
	}()
	name := c.branch()
	r, rev, err := newest(ctx, name)
	if err != nil {
		return err
	}
	if _, e := os.Stat(filepath.Join(c.Root, "rejected-"+rev)); e == nil {
		return fmt.Errorf("This build failed to launch; waiting for a newer revision")
	}
	baseline := c.Revision
	if g, ok := c.active(); ok && g.Revision != baseline && executablePresent(c.executable(g.Revision)) {
		if valid, err := ahead(ctx, baseline, g.Revision); err != nil {
			return err
		} else if valid {
			baseline = g.Revision
		}
	}
	newer, err := ahead(ctx, baseline, rev)
	if err != nil {
		return err
	}
	// Always check the branch, including when no newer tested release exists.
	var branch struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err = getJSON(ctx, "/branches/"+name, &branch); err != nil {
		return err
	}
	if !shaPattern.MatchString(branch.Commit.SHA) {
		return fmt.Errorf("Invalid %s revision returned by GitHub", name)
	}
	if !newer {
		if branch.Commit.SHA != baseline {
			pending, err := ahead(ctx, baseline, branch.Commit.SHA)
			if err != nil {
				return err
			}
			if pending {
				message = "Newer " + name + " build " + branch.Commit.SHA[:8] + " exists, but no tested update has been published yet."
			} else {
				message = "No newer tested update available. The " + name + " branch and the installed revision differ."
			}
		}
		return nil
	}
	// A release may only update to a commit on the official branch it follows.
	if rev != branch.Commit.SHA {
		ancestor, err := ahead(ctx, rev, branch.Commit.SHA)
		if err != nil {
			return err
		}
		if !ancestor {
			return fmt.Errorf("Release is not on %s", name)
		}
	}
	_ = writeJSON(path, status{Base: c.Base, Attempted: time.Now(), Message: "Preparing update " + rev[:8] + "…"})
	if err = c.stage(ctx, rev, r); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = writeJSON(filepath.Join(c.Root, "current.json"), generation{Revision: rev, Base: c.Base, Mode: c.Mode, Edition: c.Edition}); err != nil {
		return err
	}
	c.prune(rev, baseline, c.Revision)
	message = "Update " + rev[:8] + reopen
	return nil
}

func (c Config) stage(ctx context.Context, rev string, r release) error {
	lock, err := c.generationLock(rev, true)
	if err != nil {
		return fmt.Errorf("Update generation in use: %w", err)
	}
	defer lock.Close()
	dir := c.directory(rev)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	probeCtx, cancelProbe := context.WithTimeout(ctx, 10*time.Second)
	existing := probe(probeCtx, c.executable(rev), rev, c.Base)
	cancelProbe()
	if existing == nil {
		return nil
	}
	// This directory is never the active generation until validation succeeds.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(dir)
		}
	}()
	if c.Mode == "nix" {
		output := "default"
		if c.Edition == "hyperion" {
			output = "ryostore-hyperion"
		}
		ctx, cancel := context.WithTimeout(ctx, 40*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "build", "github:"+repo+"/"+rev+"#"+output, "--out-link", filepath.Join(dir, "package"), "--no-write-lock-file")
		if _, err := cmd.Output(); err != nil {
			return fmt.Errorf("Nix build failed: %w", commandFailure(err))
		}
	} else {
		name := "ryostore-linux-amd64.tar.gz"
		found := false
		for _, asset := range r.Assets {
			if asset.Name != name {
				continue
			}
			if !digestPattern.MatchString(asset.Digest) || asset.Size <= 0 || asset.Size > maxArchive {
				return fmt.Errorf("Invalid release asset digest or size")
			}
			if err := download(ctx, rev, name, asset.Digest, asset.Size, dir); err != nil {
				return err
			}
			found = true
			break
		}
		if !found {
			return fmt.Errorf("No compatible release asset")
		}
		if _, err := os.Stat(filepath.Join(dir, "share", "ryostore", "subshells", "registry.json")); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, "bin", "ryostore-content")); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := probe(ctx, c.executable(rev), rev, c.Base); err != nil {
		return fmt.Errorf("Update validation: %w", err)
	}
	success = true
	return nil
}

func download(ctx context.Context, revision, name, digest string, size int64, dir string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com/"+repo+"/releases/download/ryostore-"+revision+"/"+name, nil)
	if err != nil {
		return err
	}
	httpClient := &http.Client{Timeout: 15 * time.Minute}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Download returned HTTP %d", res.StatusCode)
	}
	f, err := os.CreateTemp(dir, ".archive-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := verifyArchive(res.Body, f, digest, size); err != nil {
		return err
	}
	return unpack(f, dir)
}

func verifyArchive(r io.Reader, f *os.File, digest string, size int64) error {
	if size <= 0 || size > maxArchive || !digestPattern.MatchString(digest) {
		return fmt.Errorf("Invalid release asset digest or size")
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(r, size+1))
	if err != nil {
		return err
	}
	if n != size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != digest {
		return fmt.Errorf("Release checksum mismatch")
	}
	_, err = f.Seek(0, io.SeekStart)
	return err
}

func unpack(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	files := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(h.Name, "./")
		if name == "." || name == "" {
			if h.Typeflag == tar.TypeDir {
				continue
			}
			return fmt.Errorf("Invalid archive root")
		}
		name = strings.TrimSuffix(name, "/")
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || !(name == "bin" || name == "share" || strings.HasPrefix(name, "bin/") || strings.HasPrefix(name, "share/")) {
			return fmt.Errorf("Unsafe archive entry %q", h.Name)
		}
		files++
		if files > 50000 || h.Size < 0 || h.Size > maxExpanded-total {
			return fmt.Errorf("Release archive too large")
		}
		total += h.Size
		dest := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(dest, 0755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
			mode := os.FileMode(0644)
			if h.Mode&0111 != 0 {
				mode = 0755
			}
			f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			if err != nil {
				return err
			}
			_, err = io.CopyN(f, tr, h.Size)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("Unsupported archive entry %q", h.Name)
		}
	}
}
