// Package model reads the corpus model, .cairn/cairn.toml, into a Model: which
// files are documents, the bars, the tiers, the types with their match tables,
// the lifecycle fields and the judge configuration.
//
// Load fills every default, rejects keys it does not know and validates what
// it reads. Every error names the TOML key and, when the key can be found in
// the file, its line. The package only describes types: working out which
// type a document has is the corpus package's job, using the match tables
// exposed here, already compiled. It imports nothing else from the module but
// tomlpos and keys, and exports the table of its keys (Keys) from which
// docs/reference/cairn-toml.md is generated.
//
// See docs/architecture.md#corpus-model-cairncairntoml
package model

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// File is the path of the model file under the repository root.
const File = ".cairn/cairn.toml"

// Model is the validated corpus model, every default filled.
type Model struct {
	Cairn     Cairn
	Corpus    Corpus
	Bars      []Bar  // lowest first; a higher bar includes every lower one
	Tiers     Tiers  // tier order and the exempt types and documents
	Types     []Type // in file order: the first match wins
	Require   []Require
	Lifecycle Lifecycle
	Judge     Judge
}

// Cairn is the [cairn] table.
type Cairn struct {
	// MinVersion is the oldest binary allowed to read this model, "N.N.N",
	// or empty for no requirement.
	MinVersion string
}

// Corpus is the [corpus] table.
type Corpus struct {
	Name               string
	Include            []string // globs from the repository root
	Exclude            []string
	Packs              []string // pack names, in layer order
	NavigationSections []string // H2 headings whose links are related edges
}

// Bar is one named bar.
type Bar struct {
	Name        string
	Description string
}

// Tiers is the [tiers] table.
type Tiers struct {
	Order               []string // a link may target the same tier or an earlier one
	Orthogonal          []string // type names exempt as source and as target
	OrthogonalDocuments []string // root-relative paths exempt the same way
}

// Type is one [types.<name>] table.
type Type struct {
	Name string
	// Tier is empty only for a type listed in Tiers.Orthogonal.
	Tier string
	// Target is the bar this type aims for, or empty for none. It is advice:
	// it never blocks a document and is never a finding.
	Target string
	Match  Match
	// MustReference holds one entry per must_reference item; an entry is the
	// alternatives joined by "|" in the file, any one of which satisfies it.
	MustReference []Alternatives
	// MayReference narrows the tier rule to these types when MayReferenceSet.
	MayReference    []string
	MayReferenceSet bool
}

// Alternatives is the type names of one must_reference entry, any of which
// satisfies it.
type Alternatives []string

// Match is a type's match table. Every key given must hold; the corpus
// package tests them. The regular expressions are compiled at load.
type Match struct {
	Directory    string // document directory, as a prefix; slash-separated, no trailing slash
	Filename     string // file name glob
	Path         string // whole-path glob, ** crosses directories
	PathRegex    *regexp.Regexp
	H1           string // first H1, as a prefix
	H1Regex      *regexp.Regexp
	ContentRegex *regexp.Regexp // against the first 50 lines; compiled multi-line

	// Source text of the three expressions, for display and --explain.
	PathRegexSource    string
	H1RegexSource      string
	ContentRegexSource string
}

// Keys returns the names of the match keys that are set, in the order the
// architecture lists them.
func (m Match) Keys() []string {
	var k []string
	add := func(set bool, name string) {
		if set {
			k = append(k, name)
		}
	}
	add(m.Directory != "", "directory")
	add(m.Filename != "", "filename")
	add(m.Path != "", "path")
	add(m.PathRegex != nil, "path_regex")
	add(m.H1 != "", "h1")
	add(m.H1Regex != nil, "h1_regex")
	add(m.ContentRegex != nil, "content_regex")
	return k
}

// Lifecycle is the [lifecycle] table: which metadata fields say a document is
// retired and what its version is. The fields themselves come from front
// matter or a pack's metadata sources.
type Lifecycle struct {
	RetiredField  string
	RetiredValues []string
	VersionField  string
}

// Judge is the [judge.*] tables. A nil pointer means the table is absent.
type Judge struct {
	Exec *JudgeExec
	LLM  *JudgeLLM
}

// JudgeExec is [judge.exec]: a command that reads a request on stdin and
// writes a response on stdout.
type JudgeExec struct {
	Command []string
	Model   string // the pinned judge, name@version, when the command wraps one
	// Env names the environment variables passed through to the command,
	// beside a minimal base. Names only: the values are read when it runs.
	Env []string
	// Timeout bounds one call; DefaultJudgeTimeout when the file gives none.
	Timeout time.Duration
	// Parallel is how many calls for one document may run at once, from 1
	// to MaxJudgeParallel; 1 when the file gives none.
	Parallel int
}

// MaxJudgeParallel is the most calls of an exec judge judge.exec.parallel
// lets run at once: more would mostly meet a provider's rate limit.
//
// See docs/architecture.md#the-exec-judge.
const MaxJudgeParallel = 8

// DefaultJudgeTimeout bounds one call of an exec judge whose table names no
// timeout. A model call is slower than a script.
//
// See docs/architecture.md#the-exec-judge.
const DefaultJudgeTimeout = 120 * time.Second

// JudgeLLM is [judge.llm]: a provider and the pinned model.
type JudgeLLM struct {
	Provider string
	Model    string
}

// Error is a problem in the model file.
type Error struct {
	File string
	Line int    // 0 when the line is not known
	Key  string // dotted TOML key, empty for a syntax error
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

// Default values for keys the file does not set.
var (
	defaultInclude    = []string{"**/*.md"}
	defaultNavigation = []string{"Related", "See Also", "References"}
	defaultBars       = []string{"structure", "substance"}
)

// defaults returns the model of a repository with no cairn.toml.
func defaults() Model {
	m := Model{
		Corpus: Corpus{
			Include:            append([]string(nil), defaultInclude...),
			NavigationSections: append([]string(nil), defaultNavigation...),
		},
		Lifecycle: Lifecycle{
			RetiredField:  "archived",
			RetiredValues: []string{"true"},
			VersionField:  "version",
		},
	}
	for _, n := range defaultBars {
		m.Bars = append(m.Bars, Bar{Name: n})
	}
	return m
}

// Load reads File from fsys. A missing file is not an error: the result is the
// default model. Any other problem, a syntax error, an unknown key or a value
// that fails validation, is returned as one error joining every *Error found.
//
// When the error is not nil the Model is the part that could be built, for
// diagnostics only: use it to say more about the error, never to run a
// command. It is empty when the file does not parse as TOML.
//
// See docs/decisions.md#d12-does-modelparse-return-a-partial-model-on-error.
func Load(fsys fs.FS) (Model, error) {
	src, err := fs.ReadFile(fsys, File)
	if errors.Is(err, fs.ErrNotExist) {
		return defaults(), nil
	}
	if err != nil {
		return Model{}, fmt.Errorf("%s: %w", File, err)
	}
	return Parse(src)
}

// Parse reads the text of a model file. See Load, which also says what the
// Model is worth when the error is not nil.
func Parse(src []byte) (Model, error) {
	var raw rawModel
	md, err := toml.Decode(string(src), &raw)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			return Model{}, &Error{File: File, Line: pe.Position.Line, Msg: pe.Message}
		}
		return Model{}, &Error{File: File, Msg: strings.TrimPrefix(err.Error(), "toml: ")}
	}
	v := newValidator(src, &md)
	m := v.build(raw)
	v.unknownKeys()
	if len(v.errs) > 0 {
		return m, errors.Join(v.errs...)
	}
	return m, nil
}
