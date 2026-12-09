// Package calibration reads a type's labelled set, the file
// .cairn/calibration/<type>.toml a person writes, and holds the rules by
// which agreement with it is stated. It grades nothing and runs nothing: the
// cli package sends the examples to a judge and counts the answers here.
//
// An example is one criterion, one expected verdict, and either a document
// bound by path to the content hash it was labelled at, or a passage written
// inline. A file records calibrated_with, the judge and the prompt hash of the
// last calibration its owner accepted; grade compares it with its own.
//
// See docs/architecture.md#calibration.
package calibration

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/rfizzle/cairn/internal/tomlpos"
)

// Dir holds one file per type: Dir/<type>.toml.
const Dir = ".cairn/calibration"

// File is the path of the labelled set of type typ.
func File(typ string) string { return Dir + "/" + typ + ".toml" }

// The expected verdicts an example may carry.
const (
	ExpectPass = "pass"
	ExpectFail = "fail"
	// ExpectNA is refused: the judge never answers it.
	ExpectNA = "n/a"
)

// MinForRate is the fewest examples in a class (labelled pass, or labelled
// fail) from which a rate is stated. Below it a count is all the data carry.
const MinForRate = 5

// TwoSided is the minimum a calibration must reach before its value is
// stated: among the examples sent, at least one labelled pass and one
// labelled fail. passSent and failSent count the examples sent in each class;
// why is the reason the value is withheld when ok is false. A labelled fail
// is what shows that a judge, or its wrapper, does not pass everything.
//
// See docs/architecture.md#calibration.
func TwoSided(passSent, failSent int) (ok bool, why string) {
	switch {
	case passSent+failSent == 0:
		return false, "no example was sent"
	case failSent == 0:
		return false, "no labelled fail was sent"
	case passSent == 0:
		return false, "no labelled pass was sent"
	}
	return true, ""
}

// Set is the labelled set of one type.
type Set struct {
	File string
	Type string
	// CalibratedWith is the judge and prompt hash the owner last accepted,
	// as Stamp writes them; "" when the file records none.
	CalibratedWith string
	Examples       []Example
}

// Example is one labelled case.
type Example struct {
	Line        int // the line of its [[example]] header
	Criterion   string
	Path        string // root-relative; "" for a text example
	ContentHash string // the content labelled, with Path
	Text        string // the passage, without Path
	Expect      string // ExpectPass or ExpectFail
	By          string
	Date        string
	Note        string
}

// Error is one problem in a calibration file.
type Error struct {
	File string
	Line int    // 0 when the line is not known
	Key  string // dotted key, empty for a syntax error
	Msg  string
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if e.Line > 0 {
		fmt.Fprintf(&b, ":%d", e.Line)
	}
	b.WriteString(": ")
	if e.Key != "" {
		b.WriteString(e.Key)
		b.WriteString(": ")
	}
	b.WriteString(e.Msg)
	return b.String()
}

// Stamp is the calibrated_with value of a judge, name@version, and the prompt
// hashes a type is graded under: the whole-document prompt hash, and after it
// the section prompt hash for a type that has a criterion naming a section.
// A change to any of them changes the stamp.
func Stamp(judge string, promptHashes ...string) string {
	return strings.Join(append([]string{judge}, promptHashes...), " ")
}

// Load reads the labelled set of typ from fsys. ok is false, with no error,
// when the type has no file. On a parse error ok is true and the set is as
// Parse returns it.
func Load(fsys fs.FS, typ string) (set Set, ok bool, err error) {
	file := File(typ)
	src, err := fs.ReadFile(fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return Set{}, false, nil
	}
	if err != nil {
		return Set{}, false, &Error{File: file, Msg: err.Error()}
	}
	set, err = Parse(file, typ, src)
	return set, true, err
}

// Types are the types that have a file in fsys, sorted: the names of the
// .toml files under Dir.
func Types(fsys fs.FS) []string {
	entries, err := fs.ReadDir(fsys, Dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".toml"); ok && !e.IsDir() {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

type rawFile struct {
	Calibration rawCalibration   `toml:"calibration"`
	Example     []map[string]any `toml:"example"`
}

type rawCalibration struct {
	Type           string `toml:"type"`
	CalibratedWith string `toml:"calibrated_with"`
}

// exampleKeys are the keys an [[example]] may have.
var exampleKeys = []string{"criterion", "path", "content_hash", "text", "expect", "by", "date", "note"}

var (
	idRE    = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	hashRE  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	dateRE  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	stampRE = regexp.MustCompile(`^[^\s/@]+@[^\s/@]+ sha256:[0-9a-f]{64}( sha256:[0-9a-f]{64})?$`)
)

// Parse reads the labelled set of typ from src, the content of file. Every
// problem is returned, joined, each an *Error with its line; beside an
// error, the set holds the examples that had none, and a caller that grades
// must not use it.
func Parse(file, typ string, src []byte) (Set, error) {
	var errs []error
	add := func(line int, key, format string, args ...any) {
		errs = append(errs, &Error{File: file, Line: line, Key: key, Msg: fmt.Sprintf(format, args...)})
	}
	var raw rawFile
	md, err := toml.Decode(string(src), &raw)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			add(pe.Position.Line, "", "%s", pe.Message)
		} else {
			add(0, "", "%s", strings.TrimPrefix(err.Error(), "toml: "))
		}
		return Set{}, errors.Join(errs...)
	}
	loc := tomlpos.New(src)
	for _, k := range md.Undecoded() {
		if len(k) > 0 && k[0] == "example" {
			continue // checked example by example below
		}
		line, _ := loc.Find(k)
		add(line, toml.Key(k).String(), "unknown key; [calibration] has type and calibrated_with, and each example is an [[example]] table")
	}

	set := Set{File: file, Type: typ, CalibratedWith: raw.Calibration.CalibratedWith}
	switch {
	case !md.IsDefined("calibration", "type"):
		add(loc.At("calibration", -1, ""), "calibration.type", "is required: the type the file labels, %q", typ)
	case raw.Calibration.Type != typ:
		add(loc.At("calibration", -1, "type"), "calibration.type", "%q does not match the file name; expected %q", raw.Calibration.Type, typ)
	}
	if c := set.CalibratedWith; c != "" && !stampRE.MatchString(c) {
		add(loc.At("calibration", -1, "calibrated_with"), "calibration.calibrated_with",
			"%q is not \"<name>@<version> sha256:<prompt hash>\", with the section prompt hash after it for a type with a section criterion: paste the last line cairn calibrate printed", c)
	}

	for i, fields := range raw.Example {
		at := func(key string) int { return loc.At("example", i, key) }
		ex := Example{Line: at("")}
		var extra []string
		for k := range fields {
			if !contains(exampleKeys, k) {
				extra = append(extra, k)
			}
		}
		sort.Strings(extra)
		for _, k := range extra {
			add(at(k), "example."+k, "unknown key; an example has %s", strings.Join(exampleKeys, ", "))
		}
		dst := map[string]*string{
			"criterion": &ex.Criterion, "path": &ex.Path, "content_hash": &ex.ContentHash, "text": &ex.Text,
			"expect": &ex.Expect, "by": &ex.By, "date": &ex.Date, "note": &ex.Note,
		}
		bad := false
		for _, k := range exampleKeys {
			v, ok := fields[k]
			if !ok {
				continue
			}
			s, isString := v.(string)
			if !isString {
				add(at(k), "example."+k, "expected a string")
				bad = true
				continue
			}
			*dst[k] = s
		}
		if len(extra) > 0 || bad {
			continue
		}
		if msgs := ex.check(); len(msgs) > 0 {
			for _, m := range msgs {
				key := "example"
				if m.key != "" {
					key += "." + m.key
				}
				add(at(m.key), key, "%s", m.msg)
			}
			continue
		}
		set.Examples = append(set.Examples, ex)
	}
	// The examples that are sound are returned beside the errors, so validate
	// can check them against the contract in the same run.
	return set, errors.Join(errs...)
}

type keyMsg struct{ key, msg string }

// check says what is wrong with the values of one example.
func (ex Example) check() []keyMsg {
	var out []keyMsg
	bad := func(key, format string, args ...any) { out = append(out, keyMsg{key, fmt.Sprintf(format, args...)}) }
	switch {
	case ex.Criterion == "":
		bad("criterion", "is required: the id of a criterion of the type's contract")
	case !idRE.MatchString(ex.Criterion):
		bad("criterion", "%q is not a criterion id", ex.Criterion)
	}
	switch ex.Expect {
	case ExpectPass, ExpectFail:
	case "":
		bad("expect", "is required: pass or fail")
	case ExpectNA:
		bad("expect", "%q is not accepted: the words are pass and fail. Calibration measures the judge, which never answers n/a, and a criterion's applies_when pattern is tested by validate", ex.Expect)
	default:
		bad("expect", "%q is not pass or fail", ex.Expect)
	}
	if strings.TrimSpace(ex.By) == "" {
		bad("by", "is required: who labelled the example")
	}
	if ex.Date != "" && !dateRE.MatchString(ex.Date) {
		bad("date", "%q is not YYYY-MM-DD", ex.Date)
	}
	switch {
	case ex.Path == "" && ex.Text == "":
		bad("", "an example needs path and content_hash, or text")
	case ex.Path != "" && ex.Text != "":
		bad("text", "an example has path or text, not both")
	case ex.Text != "":
		if strings.TrimSpace(ex.Text) == "" {
			bad("text", "may not be blank")
		}
		if ex.ContentHash != "" {
			bad("content_hash", "goes with path; a text example is its own content")
		}
	default:
		if !validPath(ex.Path) {
			bad("path", "%q is not a root-relative path with forward slashes", ex.Path)
		}
		switch {
		case ex.ContentHash == "":
			bad("content_hash", "is required with path: the content that was labelled, as grade --override prints it")
		case !hashRE.MatchString(ex.ContentHash):
			bad("content_hash", "%q is not sha256: and 64 lower case hexadecimal characters", ex.ContentHash)
		}
	}
	return out
}

// validPath says whether p is clean, relative and slash-separated, and stays
// under the root.
func validPath(p string) bool {
	return p != "" && !strings.Contains(p, `\`) && !strings.HasPrefix(p, "/") &&
		path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Majority is the verdict of the runs of one example: the verdict more than
// half the runs gave, else unknown. A tie is unknown, as it is for a stored
// grade.
func Majority(runs []string) string {
	count := map[string]int{}
	for _, v := range runs {
		count[v]++
	}
	for v, n := range count {
		if 2*n > len(runs) {
			return v
		}
	}
	return "unknown"
}

// Flipped says whether the runs of one example disagree.
func Flipped(runs []string) bool {
	for _, v := range runs[min(1, len(runs)):] {
		if v != runs[0] {
			return true
		}
	}
	return false
}

// Agreement states how many of the n examples in one class the judge agreed
// with: "3 of 4, too few to state a rate" below MinForRate, "4 of 5, 80%"
// from it, the percentage rounded down so it never overstates, and "none"
// for an empty class.
//
// See docs/architecture.md#calibration.
func Agreement(agreed, n int) string {
	switch {
	case n == 0:
		return "none"
	case n < MinForRate:
		return fmt.Sprintf("%d of %d, too few to state a rate", agreed, n)
	}
	return fmt.Sprintf("%d of %d, %d%%", agreed, n, agreed*100/n)
}
