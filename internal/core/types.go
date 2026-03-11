package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	LabelGood = "good"
	LabelBad  = "bad"
)

type AppConfig struct {
	DefaultDataset   string  `toml:"default_dataset"`
	DefaultThreshold uint16  `toml:"default_threshold"`
	PluginTimeoutMS  int     `toml:"plugin_timeout_ms"`
	BatchSize        int     `toml:"batch_size"`
	TrainSplit       float64 `toml:"train_split"`
	Seed             int64   `toml:"seed"`
}

func DefaultConfig() AppConfig {
	return AppConfig{
		DefaultDataset:   "all",
		DefaultThreshold: 32768,
		PluginTimeoutMS:  15000,
		BatchSize:        32,
		TrainSplit:       0.8,
		Seed:             42,
	}
}

func (cfg AppConfig) WithDefaults() AppConfig {
	defaults := DefaultConfig()
	if cfg.DefaultDataset == "" {
		cfg.DefaultDataset = defaults.DefaultDataset
	}
	if cfg.DefaultThreshold == 0 {
		cfg.DefaultThreshold = defaults.DefaultThreshold
	}
	if cfg.PluginTimeoutMS == 0 {
		cfg.PluginTimeoutMS = defaults.PluginTimeoutMS
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = defaults.BatchSize
	}
	if cfg.TrainSplit == 0 {
		cfg.TrainSplit = defaults.TrainSplit
	}
	if cfg.Seed == 0 {
		cfg.Seed = defaults.Seed
	}
	return cfg
}

type ContentRecord struct {
	ID          string         `json:"id,omitempty"`
	Dataset     string         `json:"dataset,omitempty"`
	Content     string         `json:"content"`
	Tags        []string       `json:"tags,omitempty"`
	Label       string         `json:"label,omitempty"`
	TargetScore *uint16        `json:"target_score,omitempty"`
	Source      string         `json:"source,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	Meta        map[string]any `json:"meta,omitempty"`
}

func (record ContentRecord) EffectiveTargetScore() (uint16, bool) {
	if record.TargetScore != nil {
		return *record.TargetScore, true
	}
	switch strings.ToLower(record.Label) {
	case LabelGood:
		return 65535, true
	case LabelBad:
		return 0, true
	default:
		return 0, false
	}
}

type PluginManifest struct {
	Name            string   `toml:"name" json:"name"`
	Version         string   `toml:"version" json:"version"`
	Description     string   `toml:"description" json:"description"`
	ProtocolVersion int      `toml:"protocol_version" json:"protocol_version"`
	Entrypoint      []string `toml:"entrypoint" json:"entrypoint,omitempty"`
	Supports        []string `toml:"supports" json:"supports"`
	RequiresModel   bool     `toml:"requires_model" json:"requires_model"`
	Tags            []string `toml:"tags" json:"tags,omitempty"`
	Directory       string   `toml:"-" json:"directory,omitempty"`
}

func (manifest PluginManifest) SupportsOp(op string) bool {
	for _, candidate := range manifest.Supports {
		if candidate == op {
			return true
		}
	}
	return false
}

type PluginScoreItem struct {
	ID      string   `json:"id,omitempty"`
	Dataset string   `json:"dataset,omitempty"`
	Content string   `json:"content"`
	Tags    []string `json:"tags,omitempty"`
}

type PluginRequest struct {
	Op        string            `json:"op"`
	Items     []PluginScoreItem `json:"items,omitempty"`
	ModelPath string            `json:"model_path,omitempty"`
	TrainPath string            `json:"train_path,omitempty"`
	TestPath  string            `json:"test_path,omitempty"`
	InputPath string            `json:"input_path,omitempty"`
	OutputDir string            `json:"output_dir,omitempty"`
	Dataset   string            `json:"dataset,omitempty"`
	Threshold *uint16           `json:"threshold,omitempty"`
}

type PluginScoreResult struct {
	ID          string   `json:"id,omitempty"`
	Score       uint16   `json:"score"`
	Explanation []string `json:"explanation,omitempty"`
}

type PluginResponse struct {
	Name          string              `json:"name,omitempty"`
	Version       string              `json:"version,omitempty"`
	Description   string              `json:"description,omitempty"`
	Supports      []string            `json:"supports,omitempty"`
	RequiresModel bool                `json:"requires_model,omitempty"`
	Tags          []string            `json:"tags,omitempty"`
	Score         *uint16             `json:"score,omitempty"`
	Explanation   []string            `json:"explanation,omitempty"`
	Results       []PluginScoreResult `json:"results,omitempty"`
	ModelPath     string              `json:"model_path,omitempty"`
	Metrics       map[string]float64  `json:"metrics,omitempty"`
	Error         string              `json:"error,omitempty"`
}

type ModelManifest struct {
	ID            string             `json:"id"`
	Scorer        string             `json:"scorer"`
	Dataset       string             `json:"dataset"`
	CreatedAt     time.Time          `json:"created_at"`
	PluginVersion string             `json:"plugin_version,omitempty"`
	ArtifactDir   string             `json:"artifact_dir"`
	ModelPath     string             `json:"model_path"`
	TrainPath     string             `json:"train_path,omitempty"`
	TestPath      string             `json:"test_path,omitempty"`
	TrainCount    int                `json:"train_count"`
	TestCount     int                `json:"test_count"`
	Metrics       map[string]float64 `json:"metrics,omitempty"`
}

type RatedRecord struct {
	ID            string   `json:"id,omitempty"`
	Dataset       string   `json:"dataset,omitempty"`
	Scorer        string   `json:"scorer"`
	Score         uint16   `json:"score"`
	Threshold     uint16   `json:"threshold"`
	Keep          bool     `json:"keep"`
	Explanation   []string `json:"explanation,omitempty"`
	Content       string   `json:"content,omitempty"`
	ModelPath     string   `json:"model_path,omitempty"`
	PluginVersion string   `json:"plugin_version,omitempty"`
}

func NewID(prefix string) string {
	buffer := make([]byte, 4)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
	}
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().UTC().Format("20060102T150405.000000000"), hex.EncodeToString(buffer))
}

func NormalizeLabel(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case LabelGood:
		return LabelGood
	case LabelBad:
		return LabelBad
	default:
		return ""
	}
}
