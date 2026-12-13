package desktopcatalog

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseProgressLine(t *testing.T) {
	prog, ok := parseProgressLine("RYOSTORE-PROGRESS download 12 100")
	if !ok || prog.Stage != "download" || prog.Done != 12 || prog.Total != 100 {
		t.Fatalf("got %+v ok=%v", prog, ok)
	}
	if _, ok := parseProgressLine("noise"); ok {
		t.Fatal("accepted noise")
	}
	if _, ok := parseProgressLine("RYOSTORE-PROGRESS weird 1 2"); ok {
		t.Fatal("accepted unknown stage")
	}
	if _, ok := parseProgressLine("RYOSTORE-PROGRESS download x 2"); ok {
		t.Fatal("accepted non-int")
	}
}

func TestRunCommandReportsProgressAndStalls(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(dir, "fake-helper")
	script := `#!/bin/sh
echo "RYOSTORE-PROGRESS download 1 10" >&2
sleep 30
echo "should not reach" >&2
exit 0
`
	if err := os.WriteFile(helper, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	old := StallTimeout
	StallTimeout = 200 * time.Millisecond
	t.Cleanup(func() { StallTimeout = old })

	var seen []InstallProgress
	parent, parentCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer parentCancel()
	ctx, cancel, bump := WithInstallStallCancel(parent)
	defer cancel()
	bump()
	ctx = WithInstallProgress(ctx, func(p InstallProgress) {
		seen = append(seen, p)
		bump()
	})

	err := runCommand(ctx, helper)
	if err == nil || !strings.Contains(err.Error(), "stalled") {
		t.Fatalf("want stall error, got %v", err)
	}
	if len(seen) != 1 || seen[0].Stage != "download" || seen[0].Done != 1 || seen[0].Total != 10 {
		t.Fatalf("progress = %+v", seen)
	}
}

func TestRunCommandSurfacesHelperError(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(dir, "fake-helper")
	script := `#!/bin/sh
echo "ryostore: boom" >&2
exit 1
`
	if err := os.WriteFile(helper, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	err := runCommand(context.Background(), helper)
	if err == nil || err.Error() != "boom" {
		t.Fatalf("got %v", err)
	}
}

func TestRunCommandIgnoresProgressOnStdoutNoise(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(dir, "fake-helper")
	script := `#!/bin/sh
echo "RYOSTORE-PROGRESS verify 5 5"
echo "ok"
exit 0
`
	if err := os.WriteFile(helper, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	var seen []InstallProgress
	ctx := WithInstallProgress(context.Background(), func(p InstallProgress) {
		seen = append(seen, p)
	})
	if err := runCommand(ctx, helper); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0].Stage != "verify" {
		t.Fatalf("progress = %+v", seen)
	}
}

func TestStallCancelDoesNotFireWithProgress(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	helper := filepath.Join(dir, "fake-helper")
	script := `#!/bin/sh
i=0
while [ "$i" -lt 5 ]; do
  echo "RYOSTORE-PROGRESS download $i 5" >&2
  i=$((i+1))
  sleep 0.05
done
exit 0
`
	if err := os.WriteFile(helper, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	old := StallTimeout
	StallTimeout = 300 * time.Millisecond
	t.Cleanup(func() { StallTimeout = old })

	parent, parentCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer parentCancel()
	ctx, cancel, bump := WithInstallStallCancel(parent)
	defer cancel()
	bump()
	ctx = WithInstallProgress(ctx, func(InstallProgress) { bump() })
	if err := runCommand(ctx, helper); err != nil {
		t.Fatal(err)
	}
}
