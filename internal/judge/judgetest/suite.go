package judgetest

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/rfizzle/cairn/internal/judge"
)

// TestJudge runs the contract every judge transport keeps against j: for any
// request it returns a response that echoes that request and passes
// judge.Validate, and it returns an error, not a response, when its context
// is done. A transport's test calls it once, with a judge that answers
// well (for exec, a helper command); it must not be skipped or subset.
func TestJudge(t *testing.T, j judge.Judge) {
	t.Helper()
	for _, c := range clauses {
		t.Run(c.name, func(t *testing.T) {
			t.Helper()
			if err := c.check(j); err != nil {
				t.Error(err)
			}
		})
	}
}

// clauses are the contract, by name.
var clauses = []struct {
	name  string
	check func(judge.Judge) error
}{
	{"Validates", validates},
	{"Echoes", echoes},
	{"Cancelled", cancelled},
}

// suiteRequests are two requests that differ in document and criterion.
func suiteRequests() ([]judge.Request, error) {
	docs := []struct {
		doc  judge.Doc
		text string
		c    judge.Criterion
	}{
		{judge.Doc{Path: "Standards/One.md", ContentHash: "sha256:" + hex64('1')}, "# One\n\nEvery change is reviewed by one person.\n",
			judge.Criterion{ID: "reviewed", ItemHash: "sha256:" + hex64('2'), Question: "Does every change get a review?", Evidence: "Quote the rule.", PassAnchor: "Every change is reviewed.", FailAnchor: "Review is optional."}},
		{judge.Doc{Path: "Standards/Two.md", ContentHash: "sha256:" + hex64('3')}, "# Two\n\n<!-- a comment -->\nReleases happen weekly.\n",
			judge.Criterion{ID: "cadence", ItemHash: "sha256:" + hex64('4'), Question: "Is the release cadence stated?", Evidence: "Quote it.", PassAnchor: "Releases are weekly.", FailAnchor: "Releases happen when ready."}},
	}
	var out []judge.Request
	for i, d := range docs {
		req, err := judge.NewRequest(d.doc, d.text, d.c, i+1)
		if err != nil {
			return nil, err
		}
		out = append(out, req)
	}
	return out, nil
}

func hex64(c byte) string {
	b := make([]byte, 64)
	for i := range b {
		b[i] = c
	}
	return string(b)
}

func validates(j judge.Judge) error {
	reqs, err := suiteRequests()
	if err != nil {
		return err
	}
	for _, req := range reqs {
		resp, err := j.Grade(context.Background(), req)
		if err != nil {
			return fmt.Errorf("%s: %w", req.Criterion.ID, err)
		}
		if _, err := judge.Validate(req, resp, ""); err != nil {
			return fmt.Errorf("%s: %w", req.Criterion.ID, err)
		}
	}
	return nil
}

func echoes(j judge.Judge) error {
	reqs, err := suiteRequests()
	if err != nil {
		return err
	}
	for _, req := range reqs {
		resp, err := j.Grade(context.Background(), req)
		if err != nil {
			return fmt.Errorf("%s: %w", req.Criterion.ID, err)
		}
		if resp.Criterion != req.Criterion.ID || resp.ContentHash != req.Doc.ContentHash {
			return fmt.Errorf("asked %s of %s, answered %q of %q", req.Criterion.ID, req.Doc.ContentHash, resp.Criterion, resp.ContentHash)
		}
	}
	return nil
}

func cancelled(j judge.Judge) error {
	reqs, err := suiteRequests()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := j.Grade(ctx, reqs[0]); err == nil {
		return errors.New("a cancelled call returned a response")
	}
	return nil
}
