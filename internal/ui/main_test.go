package ui

import (
	"os"
	"testing"
)

// No test may touch this computer: the helper that installs always fails, and
// nothing finds the package managers.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ryostore-ui-test")
	if err != nil {
		panic(err)
	}
	for k, v := range map[string]string{"RYOSTORE_CONTENT_HELPER": "/bin/false", "XDG_CACHE_HOME": dir} {
		if os.Getenv("SHOTS") == "" {
			os.Setenv(k, v)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
