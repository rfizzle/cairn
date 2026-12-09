// Package judgetest holds the judge fakes and the conformance suite every
// judge transport runs. The fakes are deterministic: the same request gives
// the same response, and nothing is called. Of the module it imports judge
// and markdown only.
//
// See docs/architecture.md#8-grader-interface.
package judgetest

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/markdown"
)

// The identity a fake answers as when it is given none, fake-judge@1, and the
// transport its responses name.
const (
	Name      = "fake-judge"
	Version   = "1"
	Transport = "fake"
)

// Fake answers every request with the answer it is given, as a well-formed
// response that echoes the request. It does not read the document: a quote
// it is given that the document lacks is the caller's test of Validate.
type Fake struct {
	Judge  judge.Identity // fake-judge@1 when zero
	Answer judge.Answer
	Usage  *judge.Usage
}

// Grade returns the response, or the context's error when it is done.
func (f Fake) Grade(ctx context.Context, req judge.Request) (judge.Response, error) {
	return respond(ctx, req, f.Judge, f.Answer, f.Usage)
}

// Fabricating answers every request with its verdict and a quote that is not
// in the text the request sent: a judge that invents its evidence.
type Fabricating struct {
	Judge   judge.Identity // fake-judge@1 when zero
	Verdict judge.Verdict
}

// Grade returns the response, or the context's error when it is done.
func (f Fabricating) Grade(ctx context.Context, req judge.Request) (judge.Response, error) {
	a := judge.Answer{Quote: Invented(req.Text), Reason: "The quoted passage settles it.", Verdict: f.Verdict}
	return respond(ctx, req, f.Judge, a, nil)
}

// Invented is a sentence that, after markdown.Normalize, is not in the
// normalised text.
func Invented(text string) string {
	norm := markdown.Normalize(text)
	q := "The document proves this criterion is met."
	for strings.Contains(norm, q) {
		q += " Again."
	}
	return q
}

func respond(ctx context.Context, req judge.Request, id judge.Identity, a judge.Answer, u *judge.Usage) (judge.Response, error) {
	if err := ctx.Err(); err != nil {
		return judge.Response{}, err
	}
	if id == (judge.Identity{}) {
		id = judge.Identity{Name: Name, Version: Version}
	}
	b, err := json.Marshal(a)
	if err != nil {
		return judge.Response{}, err
	}
	return judge.Response{
		Schema:      judge.ResponseSchema,
		Criterion:   req.Criterion.ID,
		ContentHash: req.Doc.ContentHash,
		Judge:       id,
		Answer:      string(b),
		Usage:       u,
		Transport:   Transport,
	}, nil
}
