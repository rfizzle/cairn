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
