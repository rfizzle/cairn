package calibration

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/keys"
)

const good = `[calibration]
type            = "standard"
calibrated_with = "fake-judge@1 sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

[[example]]
criterion    = "reusable"
path         = "Standards/Code Review.md"
content_hash = "sha256:89abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567"
expect       = "pass"
by           = "Platform Team"
date         = "2026-12-09"
note         = "names its terms"

[[example]]
criterion = "reusable"
text      = "Ask the usual people for review."
expect    = "fail"
by        = "Platform Team"
`

func TestLoadReadsALabelledSet(t *testing.T) {
	fsys := fstest.MapFS{File("standard"): {Data: []byte(good)}}
	set, ok, err := Load(fsys, "standard")
	if err != nil || !ok {
		t.Fatalf("Load: ok %v, err %v", ok, err)
	}
	want := Set{
		File: ".cairn/calibration/standard.toml", Type: "standard",
		CalibratedWith: "fake-judge@1 sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Examples: []Example{
			{Line: 5, Criterion: "reusable", Path: "Standards/Code Review.md", ContentHash: "sha256:89abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567",
				Expect: "pass", By: "Platform Team", Date: "2026-12-09", Note: "names its terms"},
			{Line: 14, Criterion: "reusable", Text: "Ask the usual people for review.", Expect: "fail", By: "Platform Team"},
		},
	}
	if !reflect.DeepEqual(set, want) {
		t.Errorf("got  %+v\nwant %+v", set, want)
	}
}

func TestLoadWithNoFileIsNotAnError(t *testing.T) {
	set, ok, err := Load(fstest.MapFS{}, "standard")
	if err != nil || ok || !reflect.DeepEqual(set, Set{}) {
		t.Errorf("ok %v, err %v, set %+v", ok, err, set)
	}
}

func TestTypesListsTheFiles(t *testing.T) {
	fsys := fstest.MapFS{
		File("standard"): {Data: []byte(good)}, File("value"): {Data: []byte("")},
		Dir + "/notes.txt": {Data: []byte("")}, Dir + "/sub/x.toml": {Data: []byte("")},
	}
	if got := Types(fsys); !slices.Equal(got, []string{"standard", "value"}) {
		t.Errorf("Types = %v", got)
	}
}

// Each problem is named with its line and key, and every problem of the file
// is reported in one run.
func TestParseNamesEveryProblemWithItsLine(t *testing.T) {
	src := `[calibration]
type = "value"
calibrated_with = "fake-judge@1"
colour = "blue"

[[example]]
criterion = "Reusable"
expect    = "maybe"
path      = "/etc/passwd"
text      = "both"

[[example]]
criterion    = "reusable"
path         = "Standards/Code Review.md"
expect       = "pass"
by           = "Platform Team"
date         = "9 Dec"

[[example]]
criterion = "reusable"
text      = "a passage"
content_hash = "sha256:00"
expect    = "fail"
by        = "Platform Team"
weight    = 2

[[example]]
criterion = "reusable"
expect    = "fail"
by        = 3

[[example]]
criterion = "reusable"
expect    = "fail"
by        = "Platform Team"
`
	_, err := Parse(File("standard"), "standard", []byte(src))
	if err == nil {
		t.Fatal("no error")
	}
	want := []string{
		`.cairn/calibration/standard.toml:4: calibration.colour: unknown key; [calibration] has type and calibrated_with, and each example is an [[example]] table`,
		`.cairn/calibration/standard.toml:2: calibration.type: "value" does not match the file name; expected "standard"`,
		`.cairn/calibration/standard.toml:3: calibration.calibrated_with: "fake-judge@1" is not "<name>@<version> sha256:<prompt hash>", with the section prompt hash after it for a type with a section criterion: paste the last line cairn calibrate printed`,
		`.cairn/calibration/standard.toml:7: example.criterion: "Reusable" is not a criterion id`,
		`.cairn/calibration/standard.toml:8: example.expect: "maybe" is not pass or fail`,
		`.cairn/calibration/standard.toml:6: example.by: is required: who labelled the example`,
		`.cairn/calibration/standard.toml:10: example.text: an example has path or text, not both`,
		`.cairn/calibration/standard.toml:17: example.date: "9 Dec" is not YYYY-MM-DD`,
		`.cairn/calibration/standard.toml:12: example.content_hash: is required with path: the content that was labelled, as grade --override prints it`,
		`.cairn/calibration/standard.toml:25: example.weight: unknown key; an example has criterion, path, content_hash, text, expect, by, date, note`,
		`.cairn/calibration/standard.toml:30: example.by: expected a string`,
		`.cairn/calibration/standard.toml:32: example: an example needs path and content_hash, or text`,
	}
	got := strings.Split(err.Error(), "\n")
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Errorf("not an *Error: %T", err)
	}
}

func TestParseRejectsAContentHashBesideText(t *testing.T) {
	src := "[calibration]\ntype = \"standard\"\n\n[[example]]\ncriterion = \"reusable\"\ntext = \"a passage\"\ncontent_hash = \"sha256:" + strings.Repeat("0", 64) + "\"\nexpect = \"fail\"\nby = \"P\"\n"
	_, err := Parse(File("standard"), "standard", []byte(src))
	if err == nil || !strings.Contains(err.Error(), ":7: example.content_hash: goes with path; a text example is its own content") {
		t.Errorf("err = %v", err)
	}
}

func TestParseNeedsTheType(t *testing.T) {
	_, err := Parse(File("standard"), "standard", []byte("[calibration]\n"))
	if err == nil || err.Error() != `.cairn/calibration/standard.toml:1: calibration.type: is required: the type the file labels, "standard"` {
		t.Errorf("err = %v", err)
	}
	_, err = Parse(File("standard"), "standard", []byte("[calibration\n"))
	if err == nil || !strings.HasPrefix(err.Error(), ".cairn/calibration/standard.toml:2: ") || !strings.Contains(err.Error(), "table name") {
		t.Errorf("syntax error = %v", err)
	}
}

// A type with a section criterion is stamped with both prompt hashes, and
// either one changing changes the stamp; both forms parse.
func TestStampCoversEachPromptHash(t *testing.T) {
	a, b := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	if got := Stamp("j@1", a); got != "j@1 "+a {
		t.Errorf("Stamp = %q", got)
	}
	if Stamp("j@1", a, b) == Stamp("j@1", a, a) || Stamp("j@1", a, b) == Stamp("j@1", b, b) {
		t.Error("a changed hash left the stamp as it was")
	}
	for _, s := range []string{Stamp("j@1", a), Stamp("j@1", a, b)} {
		src := "[calibration]\ntype = \"standard\"\ncalibrated_with = \"" + s + "\"\n"
		if _, err := Parse(File("standard"), "standard", []byte(src)); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestAgreementStatesARateFromFive(t *testing.T) {
	cases := []struct {
		agreed, n int
		want      string
	}{
		{0, 0, "none"},
		{3, 3, "3 of 3, too few to state a rate"},
		{2, 4, "2 of 4, too few to state a rate"},
		{4, 5, "4 of 5, 80%"},
		{2, 3 * MinForRate, "2 of 15, 13%"},
		{199, 200, "199 of 200, 99%"}, // rounded down, never up to 100%
	}
	for _, c := range cases {
		if got := Agreement(c.agreed, c.n); got != c.want {
			t.Errorf("Agreement(%d, %d) = %q, want %q", c.agreed, c.n, got, c.want)
		}
	}
}

// A value is stated only when at least one labelled pass and one labelled
// fail were sent, however many more of one class there are.
func TestTwoSidedNeedsAPassAndAFail(t *testing.T) {
	cases := []struct {
		pass, fail int
		ok         bool
		why        string
	}{
		{0, 0, false, "no example was sent"},
		{1, 0, false, "no labelled fail was sent"},
		{40, 0, false, "no labelled fail was sent"},
		{0, 1, false, "no labelled pass was sent"},
		{1, 1, true, ""},
		{30, 2, true, ""},
	}
	for _, c := range cases {
		if ok, why := TwoSided(c.pass, c.fail); ok != c.ok || why != c.why {
			t.Errorf("TwoSided(%d, %d) = %v, %q, want %v, %q", c.pass, c.fail, ok, why, c.ok, c.why)
		}
	}
}

func TestMajorityAndFlips(t *testing.T) {
	cases := []struct {
		runs    []string
		want    string
		flipped bool
	}{
		{[]string{"pass"}, "pass", false},
		{[]string{"pass", "fail"}, "unknown", true},
		{[]string{"fail", "pass", "fail"}, "fail", true},
		{[]string{"fail", "fail"}, "fail", false},
		{[]string{"pass", "unknown"}, "unknown", true},
	}
	for _, c := range cases {
		if got := Majority(c.runs); got != c.want {
			t.Errorf("Majority(%v) = %q, want %q", c.runs, got, c.want)
		}
		if got := Flipped(c.runs); got != c.flipped {
			t.Errorf("Flipped(%v) = %v", c.runs, got)
		}
	}
}

// The table is a second copy of the decoder's keys; this stops it lagging.
func TestKeysMatchTheDecoder(t *testing.T) {
	paths := keys.Paths(reflect.TypeOf(rawCalibration{}), "calibration")
	for _, k := range exampleKeys {
		paths = append(paths, "example."+k)
	}
	for _, d := range keys.Diff(Keys, paths) {
		t.Error(d)
	}
	for _, k := range Keys {
		if k.Description == "" || k.Type == "" {
			t.Errorf("%s needs a type and a description", k.Path)
		}
		if k.Type != keys.Table && k.Type != keys.TableArray && (k.Default == "" || k.Required == "" || k.Allowed == "") {
			t.Errorf("%s needs a default, a required and an allowed value", k.Path)
		}
	}
}

func TestExamplesParse(t *testing.T) {
	for _, e := range Reference.Examples {
		if _, err := Parse(File("principle"), "principle", []byte(e.Body)); err != nil {
			t.Errorf("%s: %v", e.Title, err)
		}
	}
}
