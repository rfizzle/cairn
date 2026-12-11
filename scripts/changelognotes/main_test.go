package main

import (
	"strings"
	"testing"
)

const sample = `# Changelog

## [Unreleased]

### Added

- Something new.

## [0.2.0] - 2026-02-01

### Fixed

- A bug.

## [0.1.0] - 2026-01-01

- The first.

## [0.0.1] - 2025-12-01

[Unreleased]: https://example.com/compare/v0.2.0...HEAD
[0.2.0]: https://example.com/compare/v0.1.0...v0.2.0
`

func TestExtract(t *testing.T) {
	tests := []struct {
		name, version, want, wantErr string
	}{
		{name: "present", version: "v0.2.0", want: "### Fixed\n\n- A bug.\n"},
		{name: "without the v", version: "0.2.0", want: "### Fixed\n\n- A bug.\n"},
		{name: "stops at the next heading", version: "v0.1.0", want: "- The first.\n"},
		{name: "absent", version: "v9.9.9", wantErr: `no section headed "## [9.9.9] - <date>"`},
		{name: "a prefix is not a match", version: "v0.2", wantErr: "no section headed"},
		{name: "empty before the links", version: "v0.0.1", wantErr: "is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extract(sample, tt.version)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("extract(%q) error = %v, want one containing %q", tt.version, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("extract(%q): %v", tt.version, err)
			}
			if got != tt.want {
				t.Errorf("extract(%q) = %q, want %q", tt.version, got, tt.want)
			}
		})
	}
}

func TestExtractStopsAtTheLinks(t *testing.T) {
	const last = "## [0.1.0] - 2026-01-01\n\n- The first.\n\n[0.1.0]: https://example.com/v0.1.0\n"
	got, err := extract(last, "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if want := "- The first.\n"; got != want {
		t.Errorf("extract = %q, want %q", got, want)
	}
}
