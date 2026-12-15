package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
)

func telemetry(args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "status":
			if installcounts.Enabled() {
				fmt.Println("on")
			} else {
				fmt.Println("off")
			}
			return nil
		case "enable", "disable":
			return installcounts.SetEnabled(args[0] == "enable")
		case "review":
			return reviewLatest()
		}
	}
	if len(args) == 2 && args[0] == "record" && installcounts.Product(args[1]) {
		group, id, _ := strings.Cut(args[1], "/")
		installcounts.Record(group, id)
		return nil
	}
	if len(args) == 3 && args[0] == "offer" && installcounts.Failure(args[1], args[2]) {
		return offerSummary(args[1], args[2])
	}
	return errors.New("expected telemetry status, enable, disable, review or a supported installation or failure")
}

// The local review contains exactly two allowlisted words. No journal text,
// process arguments, paths or core dump ever enter this file.
func latestPath() string { return filepath.Join(storeStateDir(), "last-failure") }

func saveFailure(app, reason string) error {
	if !installcounts.Failure(app, reason) || !filepath.IsAbs(latestPath()) || os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return errors.New("unsupported crash report")
	}
	if err := os.MkdirAll(storeStateDir(), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(storeStateDir(), ".review-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(app + "/" + reason)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return changeLatest(func() error { return os.Rename(f.Name(), latestPath()) })
}

func offerSummary(app, reason string) error {
	if err := saveFailure(app, reason); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "notify-send", "--app-name=Ryoku", "--action=review=Review report", "--action=close=Dismiss",
		app+" stopped unexpectedly", "Review a short diagnostic summary. Nothing has been shared.")
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	out, err := cmd.Output()
	if err == nil && strings.TrimSpace(string(out)) == "review" {
		return reviewLatest()
	}
	return nil
}

// Serialize only the rename or removal. Another crash can still be saved
// while the user is reading a report or waiting for the network.
func changeLatest(change func() error) error {
	dir, err := os.Open(storeStateDir())
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	return change()
}

type failureReview struct {
	file        *os.File
	app, reason string
}

func (r *failureReview) remove() {
	_ = changeLatest(func() error {
		original, err := r.file.Stat()
		if err != nil {
			return err
		}
		current, err := os.Lstat(latestPath())
		if err != nil || !os.SameFile(original, current) {
			return err
		}
		return os.Remove(latestPath())
	})
}

// The notification and Settings may open the same report at once. Keep
// the original file locked through approval, submission and cleanup.
func openReview() (*failureReview, error) {
	if !filepath.IsAbs(latestPath()) || os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return nil, os.ErrInvalid
	}
	f, err := os.OpenFile(latestPath(), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			f.Close()
		}
	}()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64 || info.Mode().Perm()&0077 != 0 {
		return nil, os.ErrInvalid
	}
	current, err := os.Lstat(latestPath())
	if err != nil || !os.SameFile(info, current) {
		return nil, os.ErrNotExist
	}
	r := &failureReview{file: f}
	if time.Since(info.ModTime()) > 24*time.Hour {
		r.remove()
		return nil, os.ErrNotExist
	}
	raw, err := io.ReadAll(io.LimitReader(f, 65))
	app, reason, ok := strings.Cut(string(raw), "/")
	if err != nil || !ok || !installcounts.Failure(app, reason) {
		return nil, os.ErrInvalid
	}
	r.app, r.reason = app, reason
	ready = true
	return r, nil
}

const (
	issueButton = "Open GitHub issue…"
	shareButton = "Share summary"
)

// Zenity exits with 1 for an extra button as well as for dismissal. Only an
// explicit label from a completed dialog represents a decision. Enter cancels.
func reviewDecision(output string, code int) (share, issue bool) {
	if code != 1 && code != 0 {
		return false, false
	}
	label := strings.TrimSuffix(output, "\n")
	return label == shareButton, label == issueButton
}

func summaryText(body string) string {
	return "Share this failure summary with Ryoku?\n\n" + body +
		"\n\nOnly this category and a random one-use code are sent to ryoku.dev. No log text, files, account or device ID. The network provider sees your IP. A report adds to a public total in groups of five. It does not create a ticket.\n\nFor a reply, open a public GitHub issue. You choose what to post under your GitHub account. No report is attached."
}

func reviewLatest() error {
	review, err := openReview()
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil
	}
	if err != nil {
		return exec.Command("zenity", "--info", "--no-markup", "--title=Ryoku diagnostics", "--text=No recent Ryoku failure to review. Nothing has been shared.").Run()
	}
	defer review.file.Close()
	app, reason := review.app, review.reason
	var issue bool
	sent, err := installcounts.ReviewFailure(context.Background(), app, reason, func(body string) bool {
		// Only the affirmative button of a trusted, local dialog can send.
		dialog := "/usr/bin/zenity"
		if _, err := os.Stat(dialog); os.IsNotExist(err) {
			dialog = "/run/current-system/sw/bin/zenity"
		}
		cmd := exec.Command(dialog, "--question", "--switch", "--no-markup", "--width=545",
			"--title=Ryoku · Review failure", "--text="+summaryText(body),
			"--extra-button=Cancel", "--extra-button="+issueButton, "--extra-button="+shareButton)
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		out, _ := cmd.Output()
		if cmd.ProcessState == nil {
			return false
		}
		var share bool
		share, issue = reviewDecision(string(out), cmd.ProcessState.ExitCode())
		return share
	})
	if issue {
		return exec.Command("xdg-open", "https://github.com/Ryoku-dev/"+app+"/issues/new").Run()
	}
	if err != nil {
		_ = exec.Command("notify-send", "Ryoku", "Could not confirm delivery. No report will be retried automatically.").Run()
		return err
	}
	if sent {
		review.remove()
		_ = exec.Command("notify-send", "Ryoku", "Summary shared. No GitHub issue was opened.").Run()
	}
	return nil
}
