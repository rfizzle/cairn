package hash

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type vectors struct {
	Content []struct{ Name, Input, Want string } `json:"content"`
	Norm    []struct {
		Name     string
		Sections []NormSection
		Want     string
	} `json:"norm"`
	Item []struct {
		Name   string
		Fields map[string]any
		Want   string
	} `json:"item"`
	Fingerprint []struct{ Name, Doc, Rule, Section, Text, Want string } `json:"fingerprint"`
	Prompt      []struct{ Name, Input, Want string }                    `json:"prompt"`
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	b, err := os.ReadFile("../../testdata/hashes.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVectors(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.Content {
		t.Run("content/"+c.Name, func(t *testing.T) {
			if got := Content([]byte(c.Input)); got != c.Want {
				t.Errorf("Content = %s, want %s", got, c.Want)
			}
		})
	}
	for _, c := range v.Norm {
		t.Run("norm/"+c.Name, func(t *testing.T) {
			if got := Norm(c.Sections); got != c.Want {
				t.Errorf("Norm = %s, want %s", got, c.Want)
			}
		})
	}
	for _, c := range v.Item {
		t.Run("item/"+c.Name, func(t *testing.T) {
			if got := Item(c.Fields); got != c.Want {
				t.Errorf("Item = %s, want %s", got, c.Want)
			}
		})
	}
	for _, c := range v.Fingerprint {
		t.Run("fingerprint/"+c.Name, func(t *testing.T) {
			if got := Fingerprint(c.Doc, c.Rule, c.Section, c.Text); got != c.Want {
				t.Errorf("Fingerprint = %s, want %s", got, c.Want)
			}
		})
	}
	if len(v.Prompt) == 0 {
		t.Error("no prompt vectors")
	}
	for _, c := range v.Prompt {
		t.Run("prompt/"+c.Name, func(t *testing.T) {
			if got := Prompt(c.Input); got != c.Want {
				t.Errorf("Prompt = %s, want %s", got, c.Want)
			}
		})
	}
}

func TestContentCRLFTwin(t *testing.T) {
	lf := "# T\n\ntext\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	if Content([]byte(lf)) != Content([]byte(crlf)) {
		t.Error("a CRLF file and its LF twin hash differently")
	}
}

func TestItemIgnoresWording(t *testing.T) {
	a := map[string]any{"id": "r", "max": 3, "message": "one"}
	b := map[string]any{"id": "r", "max": 3, "message": "two", "fix": "x"}
	if Item(a) != Item(b) {
		t.Error("message and fix changed the item hash")
	}
	if _, ok := b["message"]; !ok {
		t.Error("Item changed the caller's map")
	}
	if Item(a) == Item(map[string]any{"id": "r", "max": 4}) {
		t.Error("a changed value left the item hash unchanged")
	}
}

func TestDomainsDiffer(t *testing.T) {
	if Content(nil) == sum(PrefixNorm, "\n") {
		t.Error("two domains produced one hash")
	}
}

func TestFingerprintSeparatesFields(t *testing.T) {
	if Fingerprint("a", "b", "c", "d") == Fingerprint("a", "b\x00c", "", "d") {
		t.Error("fields run together")
	}
}

func TestHashShape(t *testing.T) {
	got := Content([]byte("x"))
	if len(got) != len("sha256:")+64 || !strings.HasPrefix(got, "sha256:") || got != strings.ToLower(got) {
		t.Errorf("hash %q is not sha256: and 64 lowercase hex", got)
	}
}
