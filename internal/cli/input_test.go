package cli

import (
	"testing"

	"sieve-filter/internal/core"
)

func TestParseRecordLineUsesStructuredContentWhenPresent(t *testing.T) {
	t.Parallel()

	record, err := parseRecordLine(`{"id":"x1","dataset":"twitter","content":"hello","label":"good","tags":["a","b"]}`, "all", []string{"default"})
	if err != nil {
		t.Fatalf("parse record line: %v", err)
	}

	if record.ID != "x1" {
		t.Fatalf("unexpected id: %q", record.ID)
	}
	if record.Dataset != "twitter" {
		t.Fatalf("unexpected dataset: %q", record.Dataset)
	}
	if record.Content != "hello" {
		t.Fatalf("unexpected content: %q", record.Content)
	}
	if record.Label != core.LabelGood {
		t.Fatalf("unexpected label: %q", record.Label)
	}
	if len(record.Tags) != 2 || record.Tags[0] != "a" || record.Tags[1] != "b" {
		t.Fatalf("unexpected tags: %#v", record.Tags)
	}
}

func TestParseRecordLineFallsBackToSerializedJSONWhenContentFieldMissing(t *testing.T) {
	t.Parallel()

	line := `{"title":"hello","body":"world"}`
	record, err := parseRecordLine(line, "all", []string{"default"})
	if err != nil {
		t.Fatalf("parse record line: %v", err)
	}

	if record.Content != line {
		t.Fatalf("expected content to preserve raw json, got %q", record.Content)
	}
	if record.Dataset != "all" {
		t.Fatalf("unexpected dataset: %q", record.Dataset)
	}
	if len(record.Tags) != 1 || record.Tags[0] != "default" {
		t.Fatalf("unexpected tags: %#v", record.Tags)
	}
}

func TestParseTagsDropsWhitespaceAndEmptyValues(t *testing.T) {
	t.Parallel()

	tags := parseTags(" alpha, ,beta,gamma ")
	if len(tags) != 3 || tags[0] != "alpha" || tags[1] != "beta" || tags[2] != "gamma" {
		t.Fatalf("unexpected tags: %#v", tags)
	}
}
