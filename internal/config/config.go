package config

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"sieve-filter/internal/core"
)

type Paths struct {
	Root               string
	ConfigFile         string
	DatasetsDir        string
	ModelsDir          string
	LogsDir            string
	PluginsDir         string
	BundledPluginsDir  string
	ExternalPluginsDir string
}

func Load() (core.AppConfig, Paths, error) {
	paths, err := DefaultPaths()
	if err != nil {
		return core.AppConfig{}, Paths{}, err
	}
	if err := ensureDirectories(paths); err != nil {
		return core.AppConfig{}, Paths{}, err
	}

	defaults := core.DefaultConfig()
	if _, err := os.Stat(paths.ConfigFile); err != nil {
		if !os.IsNotExist(err) {
			return core.AppConfig{}, Paths{}, err
		}
		if err := writeDefaultConfig(paths.ConfigFile, defaults); err != nil {
			return core.AppConfig{}, Paths{}, err
		}
	}

	var cfg core.AppConfig
	if _, err := toml.DecodeFile(paths.ConfigFile, &cfg); err != nil {
		return core.AppConfig{}, Paths{}, err
	}
	return cfg.WithDefaults(), paths, nil
}

func DefaultPaths() (Paths, error) {
	root := strings.TrimSpace(os.Getenv("SIEVE_FILTER_ROOT"))
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		root = filepath.Join(home, ".sieve", "filter")
	}
	pluginsDir := filepath.Join(root, "plugins")
	return Paths{
		Root:               root,
		ConfigFile:         filepath.Join(root, "config.toml"),
		DatasetsDir:        filepath.Join(root, "datasets"),
		ModelsDir:          filepath.Join(root, "models"),
		LogsDir:            filepath.Join(root, "logs"),
		PluginsDir:         pluginsDir,
		BundledPluginsDir:  filepath.Join(pluginsDir, "bundled"),
		ExternalPluginsDir: filepath.Join(pluginsDir, "external"),
	}, nil
}

func ensureDirectories(paths Paths) error {
	directories := []string{
		paths.Root,
		paths.DatasetsDir,
		paths.ModelsDir,
		paths.LogsDir,
		paths.PluginsDir,
		paths.BundledPluginsDir,
		paths.ExternalPluginsDir,
	}
	for _, directory := range directories {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func writeDefaultConfig(path string, cfg core.AppConfig) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := toml.NewEncoder(file)
	return encoder.Encode(cfg)
}
