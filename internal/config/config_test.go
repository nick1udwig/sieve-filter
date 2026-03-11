package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPathsUsesEnvironmentOverride(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "state")
	previous := os.Getenv("SIEVE_FILTER_ROOT")
	t.Cleanup(func() {
		if previous == "" {
			os.Unsetenv("SIEVE_FILTER_ROOT")
			return
		}
		os.Setenv("SIEVE_FILTER_ROOT", previous)
	})
	if err := os.Setenv("SIEVE_FILTER_ROOT", root); err != nil {
		t.Fatalf("set env: %v", err)
	}

	paths, err := DefaultPaths()
	if err != nil {
		t.Fatalf("default paths: %v", err)
	}
	if paths.Root != root {
		t.Fatalf("unexpected root: %q", paths.Root)
	}
	if paths.ConfigFile != filepath.Join(root, "config.toml") {
		t.Fatalf("unexpected config file: %q", paths.ConfigFile)
	}
}
