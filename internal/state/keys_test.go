package state

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/keys"
)

// The table names the keys the tool chooses; the decoder names them <name>.
var tableNames = strings.NewReplacer(
	"pins.<name>", "pins.<path>",
	"grades.<name>.<name>", "grades.<criterion>.<key>",
	"grades.<name>", "grades.<criterion>",
	"overrides.<name>", "overrides.<criterion>",
)

// The table is a second copy of the format's keys; this is what stops it
// lagging.
func TestKeysMatchTheTypes(t *testing.T) {
	paths := keys.PathsTag(reflect.TypeOf(Doc{}), "", "json")
	// Bars reads and writes its own layout: met, and a bar name beside it.
	paths = append(paths, "bars.met")
	paths = append(paths, keys.PathsTag(reflect.TypeOf(Attestation{}), "bars.<name>", "json")...)
	for i, p := range paths {
		paths[i] = tableNames.Replace(p)
	}
	for _, d := range keys.Diff(Keys, paths) {
		t.Error(d)
	}
}

func TestKeyRowsAreComplete(t *testing.T) {
	for _, k := range Keys {
		if k.Description == "" || k.Type == "" {
			t.Errorf("%s needs a type and a description", k.Path)
		}
		if k.Type != keys.Table && k.Type != keys.TableArray && (k.Default == "" || k.Required == "" || k.Allowed == "") {
			t.Errorf("%s needs a default, a required and an allowed value", k.Path)
		}
	}
}

// Each example is a file Parse accepts and Marshal writes back byte for byte,
// so the page shows the layout the tool produces.
func TestExamplesAreWhatTheToolWrites(t *testing.T) {
	for _, e := range Reference.Examples {
		d, err := Parse("example.json", []byte(e.Body))
		if err != nil {
			t.Errorf("%s: %v", e.Title, err)
			continue
		}
		if got := string(Marshal(d)); got != e.Body {
			t.Errorf("%s: Marshal writes\n%s\nwant\n%s", e.Title, got, e.Body)
		}
	}
}
