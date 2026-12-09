package model

import "testing"

func TestLifecycleIsRetired(t *testing.T) {
	l := Lifecycle{RetiredField: "status", RetiredValues: []string{"retired", "superseded"}}
	cases := []struct {
		name string
		l    Lifecycle
		meta map[string]string
		want bool
	}{
		{"a retired value", l, map[string]string{"status": "retired"}, true},
		{"another value", l, map[string]string{"status": "Superseded"}, true},
		{"space around", l, map[string]string{"status": " retired "}, true},
		{"a live value", l, map[string]string{"status": "active"}, false},
		{"no field", l, map[string]string{"owner": "Platform Team"}, false},
		{"no metadata", l, nil, false},
		{"no retired field declared", Lifecycle{}, map[string]string{"status": "retired"}, false},
		{"the default", defaults().Lifecycle, map[string]string{"archived": "true"}, true},
		{"the default, false", defaults().Lifecycle, map[string]string{"archived": "false"}, false},
	}
	for _, c := range cases {
		if got := c.l.IsRetired(c.meta); got != c.want {
			t.Errorf("%s: IsRetired = %v, want %v", c.name, got, c.want)
		}
	}
}
