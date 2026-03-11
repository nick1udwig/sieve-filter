package storage

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"sieve-filter/internal/config"
	"sieve-filter/internal/core"
)

var ErrModelNotFound = errors.New("model not found")

type Store struct {
	paths config.Paths
}

func New(paths config.Paths) *Store {
	return &Store{paths: paths}
}

func (store *Store) AppendDatasetRecord(record core.ContentRecord, feedback bool) error {
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	if record.ID == "" {
		record.ID = core.NewID("content")
	}
	if record.Dataset == "" {
		record.Dataset = core.DefaultConfig().DefaultDataset
	}

	dir := filepath.Join(store.paths.DatasetsDir, sanitizeName(record.Dataset))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	fileName := "records.jsonl"
	if feedback {
		fileName = "feedback.jsonl"
	}
	return appendJSONLine(filepath.Join(dir, fileName), record)
}

func (store *Store) LoadLabeledRecords(dataset string) ([]core.ContentRecord, error) {
	paths, err := store.datasetFiles(dataset)
	if err != nil {
		return nil, err
	}

	var records []core.ContentRecord
	for _, path := range paths {
		items, err := readContentRecords(path)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if _, ok := item.EffectiveTargetScore(); ok {
				records = append(records, item)
			}
		}
	}
	return records, nil
}

func (store *Store) CreateModelRunDir(scorer, dataset string) (string, string, error) {
	runID := core.NewID("model")
	dir := filepath.Join(store.paths.ModelsDir, sanitizeName(scorer), runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	return runID, dir, nil
}

func (store *Store) SaveModelManifest(manifest core.ModelManifest) error {
	if err := os.MkdirAll(manifest.ArtifactDir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(manifest.ArtifactDir, "manifest.json"), manifest); err != nil {
		return err
	}
	return appendJSONLine(filepath.Join(store.paths.ModelsDir, "index.jsonl"), manifest)
}

func (store *Store) LatestModelManifest(scorer, dataset string) (core.ModelManifest, error) {
	indexPath := filepath.Join(store.paths.ModelsDir, "index.jsonl")
	manifests, err := readModelManifests(indexPath)
	if err != nil {
		if os.IsNotExist(err) {
			return core.ModelManifest{}, ErrModelNotFound
		}
		return core.ModelManifest{}, err
	}

	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].CreatedAt.Before(manifests[j].CreatedAt)
	})

	for idx := len(manifests) - 1; idx >= 0; idx-- {
		manifest := manifests[idx]
		if manifest.Scorer == scorer && manifest.Dataset == dataset {
			return manifest, nil
		}
	}
	return core.ModelManifest{}, ErrModelNotFound
}

func (store *Store) AppendLog(name string, payload any) error {
	return appendJSONLine(filepath.Join(store.paths.LogsDir, fmt.Sprintf("%s.jsonl", sanitizeName(name))), payload)
}

func (store *Store) WriteJSONL(path string, records []core.ContentRecord) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	for _, record := range records {
		if err := encoder.Encode(record); err != nil {
			return err
		}
	}
	return nil
}

func ContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:8])
}

func ProbabilityToUint16(probability float64) uint16 {
	if probability <= 0 {
		return 0
	}
	if probability >= 1 {
		return math.MaxUint16
	}
	return uint16(math.Round(probability * float64(math.MaxUint16)))
}

func datasetDirs(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(root, entry.Name()))
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

func (store *Store) datasetFiles(dataset string) ([]string, error) {
	var dirs []string
	if dataset == "" || dataset == "all" {
		allDirs, err := datasetDirs(store.paths.DatasetsDir)
		if err != nil {
			return nil, err
		}
		dirs = allDirs
	} else {
		dirs = []string{filepath.Join(store.paths.DatasetsDir, sanitizeName(dataset))}
	}

	var files []string
	for _, dir := range dirs {
		for _, name := range []string{"records.jsonl", "feedback.jsonl"} {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				files = append(files, path)
			} else if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
	}
	return files, nil
}

func appendJSONLine(path string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	return encoder.Encode(payload)
}

func writeJSON(path string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}

func readContentRecords(path string) ([]core.ContentRecord, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var records []core.ContentRecord
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	for scanner.Scan() {
		var record core.ContentRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		records = append(records, record)
	}
	return records, scanner.Err()
}

func readModelManifests(path string) ([]core.ModelManifest, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var manifests []core.ModelManifest
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	for scanner.Scan() {
		var manifest core.ModelManifest
		if err := json.Unmarshal(scanner.Bytes(), &manifest); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		manifests = append(manifests, manifest)
	}
	return manifests, scanner.Err()
}

func sanitizeName(value string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", " ", "_", ":", "_")
	value = replacer.Replace(strings.TrimSpace(value))
	if value == "" {
		return "default"
	}
	return value
}
