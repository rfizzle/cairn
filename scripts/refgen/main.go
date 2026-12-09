// Command refgen writes the reference pages under docs/reference/ from the key
// tables the loader packages export. Run it from the repository root through
// `make docs`. A test in this package fails when a committed page differs from
// what the tables generate, so a page cannot disagree with the binary.
//
// To add a page, export a keys.Page from the loader package and add it to
// pages. Nothing else in this file changes.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/rfizzle/cairn/internal/calibration"
	"github.com/rfizzle/cairn/internal/keys"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/state"
)

// pages is every generated page.
func pages() []keys.Page {
	return []keys.Page{
		model.Reference,
		rule.ContractReference,
		pack.Reference,
		state.Reference,
		calibration.Reference,
	}
}

func main() {
	for _, p := range pages() {
		path := filepath.FromSlash(p.File)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "refgen:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(path, []byte(keys.Render(p)), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "refgen:", err)
			os.Exit(1)
		}
		fmt.Println("wrote", p.File)
	}
}
