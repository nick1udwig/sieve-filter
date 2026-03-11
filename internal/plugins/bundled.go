package plugins

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"sieve-filter/internal/config"
	"sieve-filter/internal/core"
)

//go:embed data/*/*.toml data/*/*.md data/*/uv.lock data/*/src/*/*.py
var bundledFS embed.FS

const bundleStampFile = ".bundle.sha256"

func EnsureBundledPlugins(paths config.Paths) error {
	release, err := acquireSyncLock(filepath.Join(paths.PluginsDir, ".bundled-sync.lock"), 10*time.Second)
	if err != nil {
		return err
	}
	defer release()

	entries, err := fs.ReadDir(bundledFS, "data")
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sourceDir := filepath.ToSlash(filepath.Join("data", entry.Name()))
		targetDir := filepath.Join(paths.BundledPluginsDir, entry.Name())
		sourceHash, err := embeddedDirHash(sourceDir)
		if err != nil {
			return err
		}
		upToDate, err := bundledPluginUpToDate(targetDir, sourceHash)
		if err != nil {
			return err
		}
		if upToDate {
			continue
		}
		if err := os.RemoveAll(targetDir); err != nil {
			return err
		}
		if err := copyEmbeddedDir(sourceDir, targetDir); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(targetDir, bundleStampFile), []byte(sourceHash), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func Discover(paths config.Paths) ([]core.PluginManifest, error) {
	var manifests []core.PluginManifest
	for _, root := range []string{paths.BundledPluginsDir, paths.ExternalPluginsDir} {
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			manifest, err := readManifest(filepath.Join(root, entry.Name()))
			if err != nil {
				return nil, err
			}
			manifests = append(manifests, manifest)
		}
	}
	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].Name < manifests[j].Name
	})
	return manifests, nil
}

func copyEmbeddedDir(sourceDir, targetDir string) error {
	return fs.WalkDir(bundledFS, sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative := strings.TrimPrefix(path, sourceDir)
		relative = strings.TrimPrefix(relative, "/")
		targetPath := targetDir
		if relative != "" {
			targetPath = filepath.Join(targetDir, filepath.FromSlash(relative))
		}
		if entry.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}
		data, err := bundledFS.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		return os.WriteFile(targetPath, data, 0o644)
	})
}

func readManifest(directory string) (core.PluginManifest, error) {
	manifestPath := filepath.Join(directory, "plugin.toml")
	var manifest core.PluginManifest
	if _, err := toml.DecodeFile(manifestPath, &manifest); err != nil {
		return core.PluginManifest{}, fmt.Errorf("load plugin manifest %s: %w", manifestPath, err)
	}
	manifest.Directory = directory
	if manifest.Name == "" {
		return core.PluginManifest{}, fmt.Errorf("plugin manifest %s is missing name", manifestPath)
	}
	if len(manifest.Entrypoint) == 0 {
		return core.PluginManifest{}, fmt.Errorf("plugin manifest %s is missing entrypoint", manifestPath)
	}
	return manifest, nil
}

func acquireSyncLock(path string, timeout time.Duration) (func(), error) {
	deadline := time.Now().Add(timeout)
	for {
		err := os.Mkdir(path, 0o755)
		if err == nil {
			return func() {
				_ = os.Remove(path)
			}, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out waiting for plugin sync lock %s", path)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func bundledPluginUpToDate(targetDir, sourceHash string) (bool, error) {
	manifestPath := filepath.Join(targetDir, "plugin.toml")
	if _, err := os.Stat(manifestPath); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}

	stampPath := filepath.Join(targetDir, bundleStampFile)
	data, err := os.ReadFile(stampPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return strings.TrimSpace(string(data)) == sourceHash, nil
}

func embeddedDirHash(sourceDir string) (string, error) {
	var files []string
	err := fs.WalkDir(bundledFS, sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)

	digest := sha256.New()
	for _, path := range files {
		data, err := bundledFS.ReadFile(path)
		if err != nil {
			return "", err
		}
		digest.Write([]byte(path))
		digest.Write([]byte{0})
		digest.Write(data)
		digest.Write([]byte{0})
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
