package state

import (
	"bytes"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name string, got []byte) []byte {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "golden", "state", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/state/ -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
	return want
}

func full() *Doc {
	return &Doc{
		HashVersion: 1,
		ContentHash: "sha256:9b2e",
		Bars: Bars{Met: "substance", Level: map[string]Attestation{
			"substance": {
				ContentHash:   "sha256:9b2e",
				ContractItems: map[string]string{"value-derivation": "sha256:aa", "required-section:requirements": "sha256:bb"},
				Date:          "2026-12-09", By: "Platform Team", Tolerated: map[string]int{},
			},
			"structure": {
				ContentHash:   "sha256:7a10",
				ContractItems: map[string]string{"required-section:purpose": "sha256:cc"},
				Date:          "2026-11-27", By: "adoption", Tolerated: map[string]int{"title-link-syntax": 7},
			},
		}},
		Pins: map[string]Pin{
			"Values/Small Reversible Changes.md": {
				Version: "1.3", NormHash: "sha256:4f1c", Commit: "3f9c2ab", Confirmed: "2026-12-09", By: "Platform Team",
			},
			"Values/Review <Promptly> & Kindly.md": {
				NormHash: "sha256:5e2d", Confirmed: "2026-12-01", By: "Platform Team", Note: "read in full",
				Deviation: &Deviation{Reason: "we differ on purpose", By: "Platform Team", Date: "2026-12-02"},
			},
		},
		Grades: map[string]map[string]Verdict{
			"prescriptive-precision": {
				"sha256:9b2e/sha256:4c1a/judge@2026-05": {Date: "2026-12-09", Evidence: "Teams should consider reviewing changes promptly.", Transport: "file", Verdict: "fail"},
			},
		},
		Overrides: map[string]Override{
			"prescriptive-precision": {Verdict: "pass", By: "Platform Team", Date: "2026-12-09", Note: "accepted"},
		},
		History: []Event{
			{Date: "2026-11-27", Event: "attest", Bar: "structure", By: "adoption", Reason: "legacy"},
			{Date: "2026-12-09", Event: "grade", By: "Platform Team", Judge: "judge@2026-05", PromptTokens: 1200, CompletionTokens: 80, CostUSD: "0.012345"},
			{Date: "2026-12-09", Event: "attest", Bar: "substance", By: "Platform Team"},
		},
	}
}

func minimal() *Doc {
	return &Doc{HashVersion: 1, ContentHash: "sha256:0001", History: []Event{}}
}

func TestGoldenAndRoundTrip(t *testing.T) {
	for name, d := range map[string]*Doc{"full.json": full(), "minimal.json": minimal()} {
		t.Run(name, func(t *testing.T) {
			want := golden(t, name, Marshal(d))
			parsed, err := Parse(name, want)
			if err != nil {
				t.Fatal(err)
			}
			if got := Marshal(parsed); !bytes.Equal(got, want) {
				t.Errorf("round trip changed the file:\n--- got\n%s\n--- want\n%s", got, want)
			}
			if !reflect.DeepEqual(parsed.Bars.Met, d.Bars.Met) || !reflect.DeepEqual(parsed.History, d.History) {
				t.Errorf("parsed doc differs from the one written")
			}
		})
	}
}

func TestSaveLoad(t *testing.T) {
	root := t.TempDir()
	if err := Save(root, "Standards/Code Review.md", full()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".cairn", "docs", "Standards", "Code Review.md.json")); err != nil {
		t.Fatal(err)
	}
	d, err := Load(root, "Standards/Code Review.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(Marshal(d), Marshal(full())) {
		t.Error("load after save differs")
	}
	if _, err := Load(root, "Standards/Missing.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing state: got %v, want ErrNotExist", err)
	}
	for _, bad := range []string{"", "../x.md", "/x.md", "a//b.md", `a\b.md`} {
		if err := Save(root, bad, full()); err == nil {
			t.Errorf("Save(%q) succeeded", bad)
		}
	}
}

func TestParseErrors(t *testing.T) {
	base := "{\n  \"bars\": {\n    \"met\": \"\"\n  },\n  \"content_hash\": \"sha256:1\",\n  \"hash_version\": 1,\n  \"history\": []\n}\n"
	tests := []struct{ name, src, want string }{
		{"unknown top key", strings.Replace(base, `"history"`, `"extra": 1,`+"\n  "+`"history"`, 1), "f.json:7: extra: unknown key"},
		{"unknown nested key", "{\n  \"bars\": {\n    \"met\": \"a\",\n    \"a\": {\"bogus\": 1}\n  },\n  \"content_hash\": \"\",\n  \"hash_version\": 1,\n  \"history\": []\n}\n", "f.json:4: bars.a.bogus: unknown key"},
		{"unknown event key", strings.Replace(base, `"history": []`, "\"history\": [\n    {\"date\": \"d\", \"event\": \"attest\", \"by\": \"x\", \"nope\": 1}\n  ]", 1), "f.json:8: history[0].nope: unknown key"},
		{"wrong type", strings.Replace(base, `"hash_version": 1`, `"hash_version": "1"`, 1), "f.json:6: hash_version: expected an integer"},
		{"syntax", "{\n  \"bars\": }\n", "f.json:2: "},
		{"empty", "", "f.json: empty file"},
		{"newer", strings.Replace(base, `"hash_version": 1`, `"hash_version": 2`, 1), "f.json: hash_version: written by a newer cairn (hash_version 2"},
		{"missing version", strings.Replace(base, `  "hash_version": 1,`+"\n", "", 1), "f.json: hash_version: missing"},
		{"trailing", base + "{}", "f.json:9: unexpected data"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("f.json", []byte(tc.src))
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Errorf("got %v, want prefix %q", err, tc.want)
			}
		})
	}
	if _, err := Parse("f.json", []byte(base)); err != nil {
		t.Errorf("valid file: %v", err)
	}
}

func TestSaveCrashKeepsOldFile(t *testing.T) {
	root := t.TempDir()
	if err := Save(root, "a.md", minimal()); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, ".cairn", "docs", "a.md.json")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rename = func(string, string) error { return errors.New("crash") }
	defer func() { rename = os.Rename }()
	if err := Save(root, "a.md", full()); err == nil {
		t.Fatal("Save succeeded despite the failed rename")
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(before, after) {
		t.Errorf("old file changed: %v", err)
	}
	ents, _ := os.ReadDir(filepath.Dir(file))
	if len(ents) != 1 {
		t.Errorf("temporary file left behind: %d entries", len(ents))
	}
}

func TestOrphans(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"a.md", "dir/b.md", "dir/c.md"} {
		d := minimal()
		d.ContentHash = "sha256:" + p
		d.Bars.Met = "structure"
		if err := Save(root, p, d); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Orphans(root, []string{"a.md", "dir/c.md"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Orphan{{Path: "dir/b.md", Met: "structure", ContentHash: "sha256:dir/b.md"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got, err := Orphans(t.TempDir(), nil); err != nil || got != nil {
		t.Errorf("no state directory: got %v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cairn", "docs", "bad.md.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Orphans(root, nil); err == nil || !strings.Contains(err.Error(), "bad.md.json") {
		t.Errorf("malformed orphan: got %v", err)
	}
}

func TestFollow(t *testing.T) {
	orphans := []Orphan{
		{Path: "old/renamed.md", Met: "substance", ContentHash: "sha256:r"},
		{Path: "old/same.md", Met: "structure", ContentHash: "sha256:s"},
		{Path: "old/rewritten.md", Met: "substance", ContentHash: "sha256:w"},
		{Path: "old/copied.md", Met: "structure", ContentHash: "sha256:c"},
	}
	renames := []Rename{{Old: "old/renamed.md", New: "new/renamed.md"}}
	hashes := map[string]string{
		"new/renamed.md": "sha256:changed",
		"new/same.md":    "sha256:s",
		"new/rewrite.md": "sha256:other",
		"new/copy1.md":   "sha256:c",
		"new/copy2.md":   "sha256:c",
	}
	got := Follow(orphans, renames, hashes)
	want := []Move{
		{From: "old/copied.md", Met: "structure"},
		{From: "old/renamed.md", To: "new/renamed.md", By: ByRename, Met: "substance"},
		{From: "old/rewritten.md", Met: "substance"},
		{From: "old/same.md", To: "new/same.md", By: ByContent, Met: "structure"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestFollowRenameBeatsContent(t *testing.T) {
	orphans := []Orphan{{Path: "a.md", ContentHash: "sha256:x"}, {Path: "b.md", ContentHash: "sha256:x"}}
	got := Follow(orphans, []Rename{{Old: "b.md", New: "n.md"}}, map[string]string{"n.md": "sha256:x"})
	if got[0].To != "" || got[1].To != "n.md" || got[1].By != ByRename {
		t.Errorf("got %+v", got)
	}
}
