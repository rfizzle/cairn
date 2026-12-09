package contract

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/keys"
)

// The tables are a second copy of the decoder's keys; this is what stops them
// lagging.
func TestFileKeysMatchTheDecoder(t *testing.T) {
	var paths []string
	for _, p := range keys.Paths(reflect.TypeOf(rawFile{}), "") {
		switch p {
		case "metadata", "section", "rule", "criterion":
			continue // free-form tables, described by their own rows
		}
		paths = append(paths, p)
	}
	for _, d := range keys.Diff(FileKeys, paths) {
		t.Error(d)
	}
}

func TestCriterionKeysMatchTheItemCheck(t *testing.T) {
	var paths []string
	for k := range criterionKeys {
		paths = append(paths, "criterion."+k)
	}
	for _, d := range keys.Diff(CriterionKeys, paths) {
		t.Error(d)
	}
}

func TestKeyRowsAreComplete(t *testing.T) {
	for _, k := range slices.Concat(FileKeys, CriterionKeys) {
		if k.Description == "" || k.Type == "" {
			t.Errorf("%s needs a type and a description", k.Path)
		}
		if k.Type != keys.Table && k.Type != keys.TableArray && (k.Default == "" || k.Required == "" || k.Allowed == "") {
			t.Errorf("%s needs a default, a required and an allowed value", k.Path)
		}
	}
}

func TestEveryExampleFileNamesItsPath(t *testing.T) {
	for _, e := range Examples {
		if !strings.HasPrefix(e.Body, "# File: .cairn/contracts/") {
			t.Errorf("%s: the body must start with a # File: line", e.Title)
		}
	}
}
