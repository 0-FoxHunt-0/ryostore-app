package main

import (
	"os"
	"os/exec"
	"testing"
)

// The store can go away while it installs something. Progress nobody reads must
// not end the install half way.
func TestAnInstallOutlivesItsReader(t *testing.T) {
	if os.Getenv("RYOSTORE_TEST_SURVIVE") == "1" {
		_ = installRequestedProduct(t.Context(), nil, "subshells", nil, []string{"x", "1", "y"})
		for range 3 {
			os.Stderr.WriteString("RYOSTORE-PROGRESS apply 1 1\n")
		}
		os.Exit(7)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAnInstallOutlivesItsReader$")
	cmd.Env, cmd.Stderr = append(os.Environ(), "RYOSTORE_TEST_SURVIVE=1"), w
	r.Close()
	err = cmd.Run()
	w.Close()
	if cmd.ProcessState.ExitCode() != 7 {
		t.Fatalf("it ended with %v", err)
	}
}
