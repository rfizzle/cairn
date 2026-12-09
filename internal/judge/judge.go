// Package judge is the pure core of grading: the request one call sends, the
// response a judge returns, the prompt, and the mechanical checks a response
// passes before anything from it may be stored. It calls no model, runs no
// command and opens no socket: a transport does that with a Request, and
// hands the Response back to Validate. Of the module it imports hash and
// markdown only.
//
// One call grades one criterion of one document. The document is untrusted
// on the way out (it is placed in the prompt as data) and the answer is
// untrusted on the way back (it is checked, never believed).
//
// See docs/architecture.md#8-grader-interface.
package judge

import (
	"context"
	"errors"

	"github.com/rfizzle/cairn/internal/markdown"
)

// The schemas of the two messages a transport carries.
const (
	RequestSchema  = "cairn.grade.request/1"
	ResponseSchema = "cairn.grade.response/1"
)

// The lengths, in characters, Validate holds an answer to. A quote longer than
// MaxQuote is cut at a word boundary, and a reason longer than MaxReason is cut
// for storage; neither is rejected.
const (
	MaxQuote  = 600
	MaxReason = 300
)

// Verdict is a judge's answer for one criterion.
type Verdict string

// The verdict vocabulary. Unknown never passes a bar.
const (
	Pass    Verdict = "pass"
	Fail    Verdict = "fail"
	Unknown Verdict = "unknown"
)

// Doc names the document graded: its root-relative path and the content hash
// of the revision read.
type Doc struct {
	Path        string `json:"path"`
	ContentHash string `json:"content_hash"`
}

// CriterionRef names the criterion graded: its id and item hash.
type CriterionRef struct {
	ID       string `json:"id"`
	ItemHash string `json:"item_hash"`
}

// Criterion is a contract criterion as the prompt needs it. The caller maps
// its contract item onto it; this package reads no contract.
type Criterion struct {
	ID         string
	ItemHash   string
	Question   string
	Evidence   string // the evidence instruction
	PassAnchor string
	FailAnchor string
}

// Request is one call: one criterion of one document, at one run. It is what
// a transport sends, as JSON, and what Validate checks the response against.
type Request struct {
	Schema     string       `json:"schema"`
	Doc        Doc          `json:"doc"`
	Criterion  CriterionRef `json:"criterion"`
	PromptHash string       `json:"prompt_hash"`
	Run        int          `json:"run"`
	Prompt     string       `json:"prompt"`
	// SharedPrefix is the prompt from its first byte up to the byte before the
	// line that starts the criterion part: the same for every criterion of one
	// document (or of one section), so a wrapper can tell its provider which
	// part repeats. Prompt always starts with it.
	SharedPrefix string `json:"shared_prefix"`
	// Text is the document text placed in the prompt, comments removed. It
	// is never sent apart from the prompt and never written: a quote is found
	// in it or not at all, so a Request without it finds no quote.
	Text string `json:"-"`
	// Quotable is the text graded after markdown.Quotable: the form of the
	// text check and ci look for a stored quote in. A quote must be found in
	// it as well as in Text after markdown.Quotable, so a verdict stored as
	// found is found again on every read. Never written.
	Quotable string `json:"-"`
}

// NewRequest renders the prompt for criterion c of the document doc whose
// text is text, for run (1 or more).
func NewRequest(doc Doc, text string, c Criterion, run int) (Request, error) {
	if err := checkRequest(doc, c, run); err != nil {
		return Request{}, err
	}
	prompt, prefix, sent, err := renderParts(promptTemplate, "", text, c)
	if err != nil {
		return Request{}, err
	}
	return Request{
		Schema:       RequestSchema,
		Doc:          doc,
		Criterion:    CriterionRef{ID: c.ID, ItemHash: c.ItemHash},
		PromptHash:   PromptHash(),
		Run:          run,
		Prompt:       prompt,
		SharedPrefix: prefix,
		Text:         sent,
		Quotable:     markdown.Quotable(text),
	}, nil
}

// NewSectionRequest is NewRequest for a criterion that names a section: only
// the heading and body of that section are sent, under the section prompt, and
// a quote must be found in them, so a sentence elsewhere in the document
// cannot support a pass. doc names the whole document.
func NewSectionRequest(doc Doc, heading, body string, c Criterion, run int) (Request, error) {
	if err := checkRequest(doc, c, run); err != nil {
		return Request{}, err
	}
	text := SectionText(heading, body)
	prompt, prefix, sent, err := renderParts(sectionPromptTemplate, heading, text, c)
	if err != nil {
		return Request{}, err
	}
	return Request{
		Schema:       RequestSchema,
		Doc:          doc,
		Criterion:    CriterionRef{ID: c.ID, ItemHash: c.ItemHash},
		PromptHash:   SectionPromptHash(),
		Run:          run,
		Prompt:       prompt,
		SharedPrefix: prefix,
		Text:         sent,
		Quotable:     markdown.Quotable(text),
	}, nil
}

// checkRequest refuses a request that names no document, criterion or run.
func checkRequest(doc Doc, c Criterion, run int) error {
	switch {
	case doc.ContentHash == "":
		return errors.New("judge: request without a content hash")
	case c.ID == "" || c.ItemHash == "":
		return errors.New("judge: request without a criterion id and item hash")
	case c.Question == "":
		return errors.New("judge: criterion " + c.ID + " has no question")
	case run < 1:
		return errors.New("judge: a run is a whole number from 1")
	}
	return nil
}

// Identity is who graded, as the response reports it. Every transport takes
// it on trust; Validate checks its shape and, when one is configured, that it
// equals the pin.
type Identity struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// String is the identity as keys and history store it: name@version.
func (i Identity) String() string {
	return i.Name + "@" + i.Version
}

// Usage is what a call cost, when the transport reports it.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty"`
	// CachedPromptTokens is the part of PromptTokens a provider served from
	// its prompt cache, when the transport reports it.
	CachedPromptTokens int    `json:"cached_prompt_tokens,omitempty"`
	CostUSD            string `json:"cost_usd,omitempty"` // a decimal string
}

// Response is what a judge returns for one Request. Criterion and
// ContentHash echo the request's criterion id and content hash; Answer is the
// model's output as text, which must hold one Answer object.
type Response struct {
	Schema      string   `json:"schema"`
	Criterion   string   `json:"criterion"`
	ContentHash string   `json:"content_hash"`
	Judge       Identity `json:"judge"`
	Answer      string   `json:"answer"`
	Usage       *Usage   `json:"usage,omitempty"`
	// Transport names what carried the response ("exec", "file"); the
	// transport sets it, never the judge, and it is not on the wire.
	Transport string `json:"-"`
}

// TransportFile is the transport a response carried as a file records: the
// request was written to a file for a grader, and its answer read back from
// one. The tool cannot tell who wrote that answer.
//
// See docs/architecture.md#the-file-transport.
const TransportFile = "file"

// FileEcho is what a response file copies from the request file it answers,
// beside the criterion and content hash every response echoes: the item
// hash, the prompt hash and the run. A request is never read back; the
// caller rebuilds it from the document and contract now and matches the echo
// against it, so a response to an older document, criterion or prompt is
// refused rather than stored under the present key.
type FileEcho struct {
	ItemHash   string
	PromptHash string
	Run        int
}

// Answer is the object the prompt asks the model for, in its key order:
// the evidence and the reason come before the verdict.
type Answer struct {
	Quote   string  `json:"quote"`
	Reason  string  `json:"reason"`
	Verdict Verdict `json:"verdict"`
}

// Judge grades one request. An implementation is a transport: it delivers
// the request and returns the response unchecked; the caller passes it to
// Validate. An error means no response, and nothing is stored.
type Judge interface {
	Grade(ctx context.Context, req Request) (Response, error)
}
