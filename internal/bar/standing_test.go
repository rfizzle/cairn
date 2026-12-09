package bar

import "testing"

func TestStanding(t *testing.T) {
	three := []string{"structure", "substance", "mastery"}
	cases := []struct {
		name        string
		bars        []string
		target, met string
		want        Position
	}{
		{"nothing met", three, "substance", "", StandingNone},
		{"met is none", three, "substance", None, StandingNone},
		{"target not a bar", three, "gold", "structure", StandingNone},
		{"met not a bar", three, "structure", "gold", StandingNone},
		{"lowest of two, target highest", three, "substance", "structure", StandingBelow},
		{"lowest, target highest", three, "mastery", "structure", StandingBelow},
		{"middle, target highest", three, "mastery", "substance", StandingBelow},
		{"lowest, target lowest", three, "structure", "structure", StandingMet},
		{"middle, target middle", three, "substance", "substance", StandingMet},
		{"highest, target highest", three, "mastery", "mastery", StandingMet},
		{"middle, target lowest", three, "structure", "substance", StandingAbove},
		{"highest, target lowest", three, "structure", "mastery", StandingAbove},
		{"highest, target middle", three, "substance", "mastery", StandingAbove},
		{"no bars", nil, "structure", "structure", StandingNone},
	}
	for _, c := range cases {
		if got := Standing(c.bars, c.target, c.met); got != c.want {
			t.Errorf("%s: Standing(%v, %q, %q) = %q, want %q", c.name, c.bars, c.target, c.met, got, c.want)
		}
	}
}
