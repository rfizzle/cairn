package cli

import (
	"strings"
	"testing"
)

func TestValidateTargetWithoutContract(t *testing.T) {
	files := map[string]string{
		".cairn/cairn.toml": okModel + "target = \"substance\"\n",
		".cairn/contracts/note.toml": `[[rule]]
id = "h"
type = "section"
empty = false
bar = "structure"
`,
	}
	code, out, errOut := validateIn(t, scratch(t, files))
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit code = %d; stderr %q", code, errOut)
	}
	want := `warning: .cairn/cairn.toml: types.note.target: target-without-contract: type "note" aims for bar "substance", but no rule, section, header, metadata rule or criterion of the type is at that bar`
	if !strings.Contains(out, want) {
		t.Errorf("output lacks the warning:\n%s", out)
	}
	files[".cairn/cairn.toml"] = okModel + "target = \"structure\"\n"
	if _, out, _ := validateIn(t, scratch(t, files)); strings.Contains(out, "target-without-contract") {
		t.Errorf("a target with a contract item at it warns:\n%s", out)
	}
}

func TestValidateRequireErrors(t *testing.T) {
	model := okModel + "target = \"gold\"\n[[require]]\ntype = \"note\"\nmin = 3\nmax = 2\n[[require]]\ntype = \"ghost\"\n"
	code, out, _ := validateIn(t, scratch(t, map[string]string{".cairn/cairn.toml": model}))
	if code != ExitUsage {
		t.Fatalf("exit code = %d", code)
	}
	for _, w := range []string{
		`.cairn/cairn.toml:8: types.note.target: "gold" is not a bar of bars.order (structure, substance)`,
		`.cairn/cairn.toml:12: require[0].max: 2 is less than min (3)`,
		`.cairn/cairn.toml:14: require[1].type: type "ghost" is not defined under [types]`,
	} {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}
