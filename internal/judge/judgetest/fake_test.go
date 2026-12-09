package judgetest

import (
	"context"
	"reflect"
	"testing"

	"github.com/rfizzle/cairn/internal/judge"
)

func TestFakeConforms(t *testing.T) {
	TestJudge(t, Fake{Answer: judge.Answer{Quote: "", Reason: "Nothing settles it.", Verdict: judge.Unknown}})
}

func TestFabricatingConforms(t *testing.T) {
	TestJudge(t, Fabricating{Verdict: judge.Pass})
}

// broken answers each request as a misbehaving transport would.
type broken func(context.Context, judge.Request) (judge.Response, error)

func (b broken) Grade(ctx context.Context, req judge.Request) (judge.Response, error) {
	return b(ctx, req)
}

// The suite fails a judge that breaks a clause, naming the clause.
func TestSuiteDetectsABrokenJudge(t *testing.T) {
	fake := Fake{Answer: judge.Answer{Reason: "r", Verdict: judge.Fail}}
	cases := map[string]judge.Judge{
		"Validates": broken(func(ctx context.Context, req judge.Request) (judge.Response, error) {
			resp, err := fake.Grade(ctx, req)
			resp.Answer = "fail"
			return resp, err
		}),
		"Echoes": broken(func(ctx context.Context, req judge.Request) (judge.Response, error) {
			resp, err := fake.Grade(ctx, req)
			resp.Criterion = "reviewed"
			return resp, err
		}),
		"Cancelled": broken(func(_ context.Context, req judge.Request) (judge.Response, error) {
			return fake.Grade(context.Background(), req)
		}),
	}
	for name, j := range cases {
		for _, c := range clauses {
			err := c.check(j)
			if c.name == name && err == nil {
				t.Errorf("%s: the suite passed a judge that breaks it", name)
			}
			if c.name == "Cancelled" && name != "Cancelled" && err != nil {
				t.Errorf("%s: Cancelled failed too: %v", name, err)
			}
		}
	}
}

func TestFakeIsDeterministic(t *testing.T) {
	reqs, err := suiteRequests()
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range []judge.Judge{
		Fake{Answer: judge.Answer{Quote: "Every change is reviewed by one person.", Reason: "r", Verdict: judge.Pass}, Usage: &judge.Usage{PromptTokens: 10}},
		Fabricating{Verdict: judge.Fail},
	} {
		a, errA := j.Grade(context.Background(), reqs[0])
		b, errB := j.Grade(context.Background(), reqs[0])
		if errA != nil || errB != nil || !reflect.DeepEqual(a, b) {
			t.Errorf("%T: %+v, %v then %+v, %v", j, a, errA, b, errB)
		}
		if a.Judge.String() != "fake-judge@1" || a.Transport != Transport {
			t.Errorf("%T: judge %s, transport %q", j, a.Judge, a.Transport)
		}
	}
}

// A judge that invents its quote never yields a pass.
func TestFabricatedQuoteReadsAsUnknown(t *testing.T) {
	reqs, err := suiteRequests()
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range reqs {
		for _, v := range []judge.Verdict{judge.Pass, judge.Fail} {
			resp, err := Fabricating{Verdict: v}.Grade(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			r, err := judge.Validate(req, resp, Name+"@"+Version)
			if err != nil {
				t.Fatal(err)
			}
			if r.Verdict != judge.Unknown || r.Quote != "" || r.Demoted != judge.DemotedNotFound {
				t.Errorf("%s answered %s: %+v", req.Criterion.ID, v, r)
			}
		}
	}
}

func TestInventedIsNotInTheText(t *testing.T) {
	q := Invented("")
	text := "Intro. " + q + " " + q + " Again. End."
	if got := Invented(text); got == q || judgeContains(text, got) {
		t.Errorf("Invented(%q) = %q", text, got)
	}
}

func judgeContains(text, q string) bool {
	req, err := judge.NewRequest(judge.Doc{ContentHash: "sha256:1"}, text, judge.Criterion{ID: "c", ItemHash: "sha256:2", Question: "q"}, 1)
	if err != nil {
		return true
	}
	resp, _ := Fake{Answer: judge.Answer{Quote: q, Reason: "r", Verdict: judge.Pass}}.Grade(context.Background(), req)
	r, err := judge.Validate(req, resp, "")
	return err != nil || r.Verdict == judge.Pass
}
