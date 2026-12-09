package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rfizzle/cairn/internal/keys"
)

// The committed pages are what the tables generate. On failure run `make docs`.
func TestPagesAreCurrent(t *testing.T) {
	for _, p := range pages() {
		got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(p.File)))
		if err != nil {
			t.Errorf("%s: %v (run make docs)", p.File, err)
			continue
		}
		if string(got) != keys.Render(p) {
			t.Errorf("%s is stale: run make docs and commit the result", p.File)
		}
	}
}
