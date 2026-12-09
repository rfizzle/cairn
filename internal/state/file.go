package state

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Dir is where state files live, relative to the corpus root.
const Dir = ".cairn/docs"

// rename is os.Rename; a test replaces it to stand in for a crash.
var rename = os.Rename

// File returns the root-relative, slash-separated path of the state file for a
// document. The .json suffix is appended, not substituted, so a.md and a
// cannot collide.
func File(doc string) string { return Dir + "/" + doc + ".json" }

func checkPath(doc string) error {
	if doc == "" || path.IsAbs(doc) || path.Clean(doc) != doc || doc == ".." || strings.HasPrefix(doc, "../") || strings.Contains(doc, `\`) {
		return fmt.Errorf("state: %q is not a slash-separated path inside the root", doc)
	}
	return nil
}

// Load reads the state of the document at doc (slash-separated, relative to
// root). When there is no state file the error wraps fs.ErrNotExist.
func Load(root, doc string) (*Doc, error) {
	if err := checkPath(doc); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File(doc))))
	if err != nil {
		return nil, err
	}
	return Parse(File(doc), b)
}

// Save writes the state of the document at doc: it writes a temporary file in
// the same directory, closes it and renames it over the target, creating
// parent directories first. A failure before the rename leaves the old file
// and no temporary file.
func Save(root, doc string, d *Doc) error {
	if err := checkPath(doc); err != nil {
		return err
	}
	target := filepath.Join(root, filepath.FromSlash(File(doc)))
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = os.Remove(name) // best effort: the write error is the one to report
		return err
	}
	if _, err := tmp.Write(Marshal(d)); err != nil {
		tmp.Close()
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := os.Chmod(name, 0o644); err != nil {
		return fail(err)
	}
	if err := rename(name, target); err != nil {
		return fail(err)
	}
	return nil
}

// Orphan is a state file whose document is not present.
type Orphan struct {
	Path        string // the document path the state file names
	Met         string // the bar the document had met, "" when none
	ContentHash string // the content last seen
}

// Orphans lists the state files under root that name no path in present, in
// path order. A state file that does not parse is an error naming it.
func Orphans(root string, present []string) ([]Orphan, error) {
	have := make(map[string]bool, len(present))
	for _, p := range present {
		have[p] = true
	}
	base := filepath.Join(root, filepath.FromSlash(Dir))
	var out []Orphan
	err := filepath.WalkDir(base, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.HasSuffix(p, ".json") {
			return nil
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return err
		}
		doc := strings.TrimSuffix(filepath.ToSlash(rel), ".json")
		if have[doc] {
			return nil
		}
		d, err := Load(root, doc)
		if err != nil {
			return err
		}
		out = append(out, Orphan{Path: doc, Met: d.Bars.Met, ContentHash: d.ContentHash})
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return out, err
}
