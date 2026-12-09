package model

import (
	"reflect"
	"testing"

	"github.com/rfizzle/cairn/internal/keys"
)

// The table is a second copy of the decoder's keys; this is what stops it
// lagging.
func TestKeysMatchTheDecoder(t *testing.T) {
	paths := keys.Paths(reflect.TypeOf(rawModel{}), "")
	// bars is a map of raw values, because bars.order sits beside the bar
	// names; its keys are written out here.
	paths = append(paths, "bars.order")
	// require is a list of tables, which Paths takes for one value; its keys
	// are written out here.
	for i, p := range paths {
		if p == "require" {
			paths = append(paths[:i], paths[i+1:]...)
			break
		}
	}
	paths = append(paths, keys.Paths(reflect.TypeOf(rawRequire{}), "require")...)
	paths = append(paths, keys.Paths(reflect.TypeOf(rawBar{}), "bars.<name>")...)
	for _, d := range keys.Diff(Keys, paths) {
		t.Error(d)
	}
}

func TestKeysTablesHaveKeysOrDescription(t *testing.T) {
	for _, k := range Keys {
		if k.Description == "" {
			t.Errorf("%s has no description", k.Path)
		}
		if k.Type == "" {
			t.Errorf("%s has no type", k.Path)
		}
		if k.Type != keys.Table && (k.Default == "" || k.Required == "" || k.Allowed == "") {
			t.Errorf("%s needs a default, a required and an allowed value", k.Path)
		}
	}
}
