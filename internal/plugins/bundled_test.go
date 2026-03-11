package plugins

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"sieve-filter/internal/config"
)

func TestEnsureBundledPluginsPreservesExistingVirtualenvWhenBundleIsUnchanged(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	paths := config.Paths{
		Root:               root,
		ConfigFile:         filepath.Join(root, "config.toml"),
		DatasetsDir:        filepath.Join(root, "datasets"),
		ModelsDir:          filepath.Join(root, "models"),
		LogsDir:            filepath.Join(root, "logs"),
		PluginsDir:         filepath.Join(root, "plugins"),
		BundledPluginsDir:  filepath.Join(root, "plugins", "bundled"),
		ExternalPluginsDir: filepath.Join(root, "plugins", "external"),
	}
	if err := os.MkdirAll(paths.BundledPluginsDir, 0o755); err != nil {
		t.Fatalf("mkdir bundled plugins: %v", err)
	}

	if err := EnsureBundledPlugins(paths); err != nil {
		t.Fatalf("first ensure bundled plugins: %v", err)
	}

	heuristicDir := filepath.Join(paths.BundledPluginsDir, "heuristic")
	sentinelPath := filepath.Join(heuristicDir, ".venv", "sentinel.txt")
	if err := os.MkdirAll(filepath.Dir(sentinelPath), 0o755); err != nil {
		t.Fatalf("mkdir sentinel parent: %v", err)
	}
	if err := os.WriteFile(sentinelPath, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	if err := EnsureBundledPlugins(paths); err != nil {
		t.Fatalf("second ensure bundled plugins: %v", err)
	}

	if _, err := os.Stat(sentinelPath); err != nil {
		t.Fatalf("expected sentinel to survive unchanged bundle sync, got %v", err)
	}
}

func TestEmbeddedDirHashChangesWhenPluginNameChanges(t *testing.T) {
	t.Parallel()

	heuristicHash, err := embeddedDirHash("data/heuristic")
	if err != nil {
		t.Fatalf("hash heuristic: %v", err)
	}
	naiveBayesHash, err := embeddedDirHash("data/naive_bayes")
	if err != nil {
		t.Fatalf("hash naive-bayes: %v", err)
	}
	if heuristicHash == naiveBayesHash {
		t.Fatalf("expected different bundled plugins to have different hashes")
	}
}

func TestEnsureBundledPluginsAllowsConcurrentCalls(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	paths := config.Paths{
		Root:               root,
		ConfigFile:         filepath.Join(root, "config.toml"),
		DatasetsDir:        filepath.Join(root, "datasets"),
		ModelsDir:          filepath.Join(root, "models"),
		LogsDir:            filepath.Join(root, "logs"),
		PluginsDir:         filepath.Join(root, "plugins"),
		BundledPluginsDir:  filepath.Join(root, "plugins", "bundled"),
		ExternalPluginsDir: filepath.Join(root, "plugins", "external"),
	}
	if err := os.MkdirAll(paths.PluginsDir, 0o755); err != nil {
		t.Fatalf("mkdir plugins: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- EnsureBundledPlugins(paths)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent ensure bundled plugins: %v", err)
		}
	}
}
