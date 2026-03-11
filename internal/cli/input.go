package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"sieve-filter/internal/core"
)

func readText(path string) (string, error) {
	return readTextFrom(path, os.Stdin)
}

func readTextFrom(path string, stdin io.Reader) (string, error) {
	reader, closeFn, err := openReader(path, stdin)
	if err != nil {
		return "", err
	}
	defer closeFn()

	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return "", fmt.Errorf("no input content provided")
	}
	return content, nil
}

func readRecords(path, defaultDataset string, defaultTags []string, label string, targetScore *uint16, source string) ([]core.ContentRecord, error) {
	return readRecordsFrom(path, os.Stdin, defaultDataset, defaultTags, label, targetScore, source)
}

func readRecordsFrom(path string, stdin io.Reader, defaultDataset string, defaultTags []string, label string, targetScore *uint16, source string) ([]core.ContentRecord, error) {
	reader, closeFn, err := openReader(path, stdin)
	if err != nil {
		return nil, err
	}
	defer closeFn()

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1024), 1024*1024)

	var records []core.ContentRecord
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		record, err := parseRecordLine(line, defaultDataset, defaultTags)
		if err != nil {
			return nil, err
		}
		if label != "" && record.Label == "" {
			record.Label = label
		}
		if targetScore != nil && record.TargetScore == nil {
			score := *targetScore
			record.TargetScore = &score
		}
		if source != "" {
			record.Source = source
		}
		if record.CreatedAt.IsZero() {
			record.CreatedAt = time.Now().UTC()
		}
		if record.ID == "" {
			record.ID = core.NewID("content")
		}
		if record.Dataset == "" {
			record.Dataset = defaultDataset
		}
		if len(record.Tags) == 0 {
			record.Tags = defaultTags
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func parseRecordLine(line, defaultDataset string, defaultTags []string) (core.ContentRecord, error) {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "{") {
		var raw map[string]any
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
			return core.ContentRecord{}, fmt.Errorf("parse json line: %w", err)
		}

		record := core.ContentRecord{
			Content:   trimmed,
			Dataset:   defaultDataset,
			Tags:      append([]string(nil), defaultTags...),
			CreatedAt: time.Now().UTC(),
		}
		if value, ok := raw["id"].(string); ok {
			record.ID = value
		}
		if value, ok := raw["dataset"].(string); ok && value != "" {
			record.Dataset = value
		}
		if value, ok := raw["content"].(string); ok && value != "" {
			record.Content = value
		}
		if value, ok := raw["label"].(string); ok {
			record.Label = core.NormalizeLabel(value)
		}
		if value, ok := raw["target_score"].(float64); ok {
			score := uint16(value)
			record.TargetScore = &score
		}
		if value, ok := raw["tags"].([]any); ok {
			record.Tags = nil
			for _, item := range value {
				if tag, ok := item.(string); ok {
					record.Tags = append(record.Tags, tag)
				}
			}
		}
		return record, nil
	}

	return core.ContentRecord{
		Content:   trimmed,
		Dataset:   defaultDataset,
		Tags:      append([]string(nil), defaultTags...),
		CreatedAt: time.Now().UTC(),
	}, nil
}

func parseTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	tags := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			tags = append(tags, value)
		}
	}
	return tags
}

func openReader(path string, defaultReader io.Reader) (io.Reader, func() error, error) {
	if path == "" {
		return defaultReader, func() error { return nil }, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, file.Close, nil
}
