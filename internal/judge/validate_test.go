package judge

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/markdown"
)

// fakeJudge is the identity the tests answer as.
var fakeJudge = Identity{Name: "fake-judge", Version: "1"}

// rotaRequest is a request for the fixture criterion on the fixture document.
func rotaRequest(t *testing.T) Request {
	t.Helper()
	req, err := NewRequest(rotaDoc, rota(t), motivation, 1)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// answer is a response to req carrying the answer a, as a model writes it.
func answer(req Request, a Answer) Response {
	b, _ := json.Marshal(a)
	return Response{Schema: ResponseSchema, Criterion: req.Criterion.ID, ContentHash: req.Doc.ContentHash, Judge: fakeJudge, Answer: string(b), Transport: "exec"}
}

// rotaQuote is a passage of the fixture document.
const rotaQuote = "A named reviewer of the day removes that doubt and makes the turnaround in the standard easier to meet."

// rejected asserts that err is a Rejection naming check.
func rejected(t *testing.T, err error, check string) {
	t.Helper()
	var r *Rejection
	if !errors.As(err, &r) {
		t.Fatalf("error %v, want a rejection naming %s", err, check)
	}
	if r.Check != check {
		t.Errorf("rejected for %s (%v), want %s", r.Check, r, check)
	}
}

func TestValidateRejects(t *testing.T) {
	long := strings.Repeat("word ", MaxQuote/5) + "more"
	cases := []struct {
		name  string
		edit  func(*Response)
		pin   string
		check string
	}{
		{"wrong schema", func(r *Response) { r.Schema = "cairn.grade.response/2" }, "", CheckSchema},
		{"no schema", func(r *Response) { r.Schema = "" }, "", CheckSchema},
		{"no identity", func(r *Response) { r.Judge = Identity{} }, "", CheckIdentity},
		{"no version", func(r *Response) { r.Judge.Version = "" }, "", CheckIdentity},
		{"slash in the name", func(r *Response) { r.Judge.Name = "vendor/model" }, "", CheckIdentity},
		{"at in the name", func(r *Response) { r.Judge.Name = "a@b" }, "", CheckIdentity},
		{"space in the version", func(r *Response) { r.Judge.Version = "2026 12" }, "", CheckIdentity},
		{"control character", func(r *Response) { r.Judge.Name = "judge\x1b[31m" }, "", CheckIdentity},
		{"identity too long", func(r *Response) { r.Judge.Name = strings.Repeat("j", maxIdentity+1) }, "", CheckIdentity},
		{"identity not the pin", func(*Response) {}, "example-judge@2026-12", CheckPin},
		{"version not the pin's", func(r *Response) { r.Judge.Version = "2" }, "fake-judge@1", CheckPin},
		{"another criterion", func(r *Response) { r.Criterion = "single-purpose" }, "", CheckEcho},
		{"no criterion", func(r *Response) { r.Criterion = "" }, "", CheckEcho},
		{"another content hash", func(r *Response) { r.ContentHash = "sha256:3333" }, "", CheckEcho},
		{"negative tokens", func(r *Response) { r.Usage = &Usage{PromptTokens: -1} }, "", CheckUsage},
		{"negative cached tokens", func(r *Response) { r.Usage = &Usage{PromptTokens: 10, CachedPromptTokens: -1} }, "", CheckUsage},
		{"cached tokens above the prompt's", func(r *Response) { r.Usage = &Usage{PromptTokens: 10, CachedPromptTokens: 11} }, "", CheckUsage},
		{"cached tokens without a prompt count", func(r *Response) { r.Usage = &Usage{CachedPromptTokens: 1} }, "", CheckUsage},
		{"cost not a decimal", func(r *Response) { r.Usage = &Usage{CostUSD: "$0.01"} }, "", CheckUsage},
		{"answer is prose", func(r *Response) { r.Answer = "The document passes." }, "", CheckAnswer},
		{"answer is empty", func(r *Response) { r.Answer = "" }, "", CheckAnswer},
		{"answer after prose", func(r *Response) { r.Answer = `Here: {"quote":"","reason":"r","verdict":"fail"}` }, "", CheckAnswer},
		{"two objects", func(r *Response) {
			r.Answer = `{"quote":"","reason":"r","verdict":"fail"} {"quote":"","reason":"r","verdict":"pass"}`
		}, "", CheckAnswer},
		{"an array", func(r *Response) { r.Answer = `[{"quote":"","reason":"r","verdict":"fail"}]` }, "", CheckAnswer},
		{"a key missing", func(r *Response) { r.Answer = `{"reason":"r","verdict":"fail"}` }, "", CheckAnswer},
		{"another key", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":"fail","score":9}` }, "", CheckAnswer},
		{"a key twice", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":"fail","verdict":"pass"}` }, "", CheckAnswer},
		{"a key twice, escaped", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":"fail","verdict":"pass"}` }, "", CheckAnswer},
		{"a null quote", func(r *Response) { r.Answer = `{"quote":null,"reason":"r","verdict":"fail"}` }, "", CheckAnswer},
		{"a verdict not a string", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":true}` }, "", CheckAnswer},
		{"two fences", func(r *Response) {
			r.Answer = "```json\n{\"quote\":\"\",\"reason\":\"r\",\"verdict\":\"fail\"}\n```\n```\n{}\n```"
		}, "", CheckAnswer},
		{"verdict outside the vocabulary", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":"maybe"}` }, "", CheckVerdict},
		{"verdict in capitals", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":"PASS"}` }, "", CheckVerdict},
		// Whether a criterion applies is decided by the tool from the
		// contract, never by the judge: a judge that answers n/a is rejected.
		{"verdict not applicable", func(r *Response) { r.Answer = `{"quote":"","reason":"r","verdict":"n/a"}` }, "", CheckVerdict},
		{"quote over the cap", func(r *Response) {
			b, _ := json.Marshal(Answer{Quote: long, Reason: "r", Verdict: Pass})
			r.Answer = string(b)
		}, "", CheckQuote},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := rotaRequest(t)
			resp := answer(req, Answer{Quote: rotaQuote, Reason: "Names the problem.", Verdict: Pass})
			c.edit(&resp)
			got, err := Validate(req, resp, c.pin)
			rejected(t, err, c.check)
			if got != (Result{}) {
				t.Errorf("a rejected response yielded %+v", got)
			}
		})
	}
}

// The quote is read after markdown.Quotable, and stored in that form: the
// form the reading commands look for.
func TestValidateStoresTheQuotableQuote(t *testing.T) {
	req := rotaRequest(t)
	given := "[[Code Review]] asks for a first   response\nwithin hours"
	r, err := Validate(req, answer(req, Answer{Quote: given, Reason: "Names the problem.", Verdict: Pass}), "fake-judge@1")
	if err != nil {
		t.Fatal(err)
	}
	want := Result{
		Criterion: motivation.ID, ContentHash: rotaDoc.ContentHash, ItemHash: motivation.ItemHash, PromptHash: PromptHash(), Run: 1, Transport: "exec",
		Judge: "fake-judge@1", Verdict: Pass, Answered: Pass, Quote: "Code Review asks for a first response within hours", Reason: "Names the problem.", Note: "Names the problem.",
	}
	if r != want {
		t.Errorf("result %+v, want %+v", r, want)
	}
	if k := r.Key(); k != rotaDoc.ContentHash+"/"+motivation.ItemHash+"/"+PromptHash()+"/fake-judge@1/1" {
		t.Errorf("key %s", k)
	}
}

// markupDoc is a document whose passages carry inline markup.
const markupDoc = "# Access\n\n## Defaults are *denials*\n\n" +
	"**Permissive defaults convert omission into access.** When a system defaults to " +
	"\"allow unless explicitly denied,\" every resource is exposed.\n\n" +
	"A _deny_ rule needs `deny_all` and a [policy file](https://example.com/p_1) to hold.\n\n" +
	"The second paragraph starts here.\n\n<!-- The hidden note is never quotable. -->\n"

// A quote that leaves out, or keeps, the inline markup of its passage is
// found; one with words the passage does not have in that order is not.
func TestValidateFindsAQuoteWithoutItsMarkup(t *testing.T) {
	cases := []struct {
		name, quote string
		want        Verdict
	}{
		{"bold lead without its asterisks", "Permissive defaults convert omission into access. When a system defaults to \"allow unless explicitly denied,\" every resource", Pass},
		{"bold lead with its asterisks", "**Permissive defaults convert omission into access.** When a system", Pass},
		{"curly quotation marks", "defaults to “allow unless explicitly denied,” every resource", Pass},
		{"italic", "A deny rule needs", Pass},
		{"code ticks", "rule needs deny_all and a", Pass},
		{"link text", "and a policy file to hold.", Pass},
		{"link as written", "and a [policy file](https://example.com/p_1) to hold.", Pass},
		{"heading without its marker", "Defaults are denials Permissive defaults", Pass},
		{"heading with its marker", "## Defaults are *denials*", Pass},
		{"across a paragraph break", "to hold. The second paragraph", Pass},
		{"words deleted between two fragments", "Permissive defaults convert every resource is exposed.", Unknown},
		{"a paragraph's end skipped", "a policy file The second paragraph starts", Unknown},
		{"a link target", "https://example.com/p_1", Unknown},
		{"text of a comment", "The hidden note is never quotable.", Unknown},
		{"invented", "Permissive defaults are always safe.", Unknown},
	}
	whole, err := NewRequest(rotaDoc, markupDoc, motivation, 1)
	if err != nil {
		t.Fatal(err)
	}
	sec, err := NewSectionRequest(rotaDoc, "Defaults are *denials*", strings.SplitN(markupDoc, "*denials*\n", 2)[1], motivation, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		for what, req := range map[string]Request{"document": whole, "section": sec} {
			t.Run(c.name+" in the "+what, func(t *testing.T) {
				r, err := Validate(req, answer(req, Answer{Quote: c.quote, Reason: "r", Verdict: Pass}), "")
				if err != nil {
					t.Fatal(err)
				}
				if r.Verdict != c.want {
					t.Errorf("verdict %s (demoted %q), want %s", r.Verdict, r.Demoted, c.want)
				}
				if c.want == Pass && r.Quote != markdown.Quotable(c.quote) {
					t.Errorf("stored quote %q, want it after markdown.Quotable", r.Quote)
				}
			})
		}
	}
}

func TestValidateNeedsATransport(t *testing.T) {
	req := rotaRequest(t)
	resp := answer(req, Answer{Quote: rotaQuote, Reason: "r", Verdict: Pass})
	resp.Transport = ""
	_, err := Validate(req, resp, "")
	var r *Rejection
	if err == nil || errors.As(err, &r) {
		t.Errorf("error %v, want a caller's error", err)
	}
}

func TestValidateReadsAnUnquotedVerdictAsUnknown(t *testing.T) {
	cases := []struct {
		name, quote string
		verdict     Verdict
		want        Verdict
		demoted     string
		stored      string
	}{
		{"pass, quote invented", "Every request waits three days on average.", Pass, Unknown, DemotedNotFound, ""},
		{"pass, quote from the examples", motivation.PassAnchor, Pass, Unknown, DemotedNotFound, ""},
		{"pass, no quote", "", Pass, Unknown, DemotedNoQuote, ""},
		{"pass, blank quote", " \n\t", Pass, Unknown, DemotedNoQuote, ""},
		{"pass, quote of a header comment", "Owner: Platform Team", Pass, Unknown, DemotedNotFound, ""},
		{"pass, quote is a whole comment", "<!-- Owner: Platform Team -->", Pass, Unknown, DemotedNoQuote, ""},
		{"fail, quote invented", "Nothing is said about waiting.", Fail, Unknown, DemotedNotFound, ""},
		{"fail, no quote", "", Fail, Fail, "", ""},
		{"fail, quote found", rotaQuote, Fail, Fail, "", rotaQuote},
		{"unknown, quote invented", "Invented.", Unknown, Unknown, "", ""},
		{"pass, quote found", rotaQuote, Pass, Pass, "", rotaQuote},
		{"pass, one-character quote found", "A", Pass, Unknown, DemotedShort, ""},
		{"pass, quote of the minimum length", "named review", Pass, Pass, "", "named review"},
		{"pass, quote under the minimum", "A named", Pass, Unknown, DemotedShort, ""},
		{"fail, short quote found", "A named", Fail, Fail, "", "A named"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := rotaRequest(t)
			r, err := Validate(req, answer(req, Answer{Quote: c.quote, Reason: "r", Verdict: c.verdict}), "")
			if err != nil {
				t.Fatal(err)
			}
			if r.Verdict != c.want || r.Answered != c.verdict || r.Demoted != c.demoted || r.Quote != c.stored {
				t.Errorf("verdict %s (answered %s, demoted %q, quote %q), want %s (%q, quote %q)", r.Verdict, r.Answered, r.Demoted, r.Quote, c.want, c.demoted, c.stored)
			}
			if r.Demoted == DemotedNotFound && r.Unfound == "" {
				t.Error("the unfound quote is not kept for printing")
			}
		})
	}
}

// Text removed before sending can never be quoted, even when the document
// read holds it: the quote is looked for in what the prompt carried.
func TestValidateFindsNothingTheRequestDidNotSend(t *testing.T) {
	doc := "# Proposal\n\n<!-- The motivation is concrete and has evidence. -->\nWe like rotas.\n"
	req, err := NewRequest(rotaDoc, doc, motivation, 1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Validate(req, answer(req, Answer{Quote: "The motivation is concrete and has evidence.", Reason: "r", Verdict: Pass}), "")
	if err != nil || r.Verdict != Unknown || r.Quote != "" {
		t.Errorf("a quote from a comment: %+v, %v", r, err)
	}
	// A comment that a first removal leaves behind: the prompt carried
	// "A <!-- the hidden words --> B", and its words are no more quotable
	// than any other comment's.
	nested := "# P\n\nA <!-<!-- x -->- the hidden words --> B\n"
	nreq, err := NewRequest(rotaDoc, nested, motivation, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nreq.Text, "A <!-- the hidden words --> B") {
		t.Error("the fixture no longer leaves a comment behind")
	}
	for _, q := range []string{"the hidden words", "A <!-- the hidden words --> B"} {
		r, err = Validate(nreq, answer(nreq, Answer{Quote: q, Reason: "r", Verdict: Pass}), "")
		if err != nil || r.Verdict != Unknown || r.Quote != "" {
			t.Errorf("a quote of %q from a comment left behind: %+v, %v", q, r, err)
		}
	}
	// A request read back without its text finds no quote at all.
	req.Text = ""
	r, err = Validate(req, answer(req, Answer{Quote: "We like rotas.", Reason: "r", Verdict: Pass}), "")
	if err != nil || r.Verdict != Unknown {
		t.Errorf("a request without text: %+v, %v", r, err)
	}
}

// A long reason is cut for storage and kept whole for printing; it is never
// a rejection.
func TestValidateCutsALongReason(t *testing.T) {
	req := rotaRequest(t)
	reason := strings.Repeat("é", MaxReason-1) + "\nab" + strings.Repeat("c", 500)
	r, err := Validate(req, answer(req, Answer{Quote: rotaQuote, Reason: reason, Verdict: Pass}), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Reason != reason {
		t.Error("the reason to print is not whole")
	}
	if n := len([]rune(r.Note)); n != MaxReason || strings.Contains(r.Note, "\n") || !strings.HasSuffix(r.Note, "é ") {
		t.Errorf("note of %d characters: %q", n, r.Note)
	}
}

func TestValidateAcceptsAFencedAnswerAndThePin(t *testing.T) {
	req := rotaRequest(t)
	resp := answer(req, Answer{})
	resp.Answer = "\n```json\n{\"quote\": \"" + rotaQuote + "\", \"reason\": \"r\", \"verdict\": \"pass\"}\n```\n"
	resp.Usage = &Usage{PromptTokens: 1180, CompletionTokens: 64, CostUSD: "0.0091"}
	r, err := Validate(req, resp, "fake-judge@1")
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != Pass || r.Usage != *resp.Usage {
		t.Errorf("result %+v", r)
	}
}

// A response whose usage carries cached_prompt_tokens decodes and validates,
// and the count comes back on the result.
func TestCachedPromptTokensAreAccepted(t *testing.T) {
	raw := `{"schema":"cairn.grade.response/1","criterion":"c","content_hash":"sha256:1",` +
		`"judge":{"name":"example-judge","version":"2026-12"},"answer":"{}",` +
		`"usage":{"prompt_tokens":1180,"cached_prompt_tokens":900}}`
	resp, err := DecodeResponse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage == nil || resp.Usage.CachedPromptTokens != 900 {
		t.Fatalf("usage %+v", resp.Usage)
	}
	req := rotaRequest(t)
	ok := answer(req, Answer{})
	ok.Answer = `{"quote": "` + rotaQuote + `", "reason": "r", "verdict": "pass"}`
	ok.Usage = &Usage{PromptTokens: 1180, CachedPromptTokens: 1180}
	r, err := Validate(req, ok, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Usage.CachedPromptTokens != 1180 {
		t.Errorf("result usage %+v", r.Usage)
	}
}

func TestDecodeResponse(t *testing.T) {
	good := `{"schema":"cairn.grade.response/1","criterion":"c","content_hash":"sha256:1",` +
		`"judge":{"name":"example-judge","version":"2026-12"},"answer":"{}",` +
		`"usage":{"prompt_tokens":1180,"completion_tokens":64,"cost_usd":"0.0091"}}`
	resp, err := DecodeResponse([]byte("\n" + good + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Response{Schema: ResponseSchema, Criterion: "c", ContentHash: "sha256:1", Judge: Identity{Name: "example-judge", Version: "2026-12"}, Answer: "{}",
		Usage: &Usage{PromptTokens: 1180, CompletionTokens: 64, CostUSD: "0.0091"}}
	if resp.Usage == nil || *resp.Usage != *want.Usage {
		t.Fatalf("usage %+v", resp.Usage)
	}
	resp.Usage, want.Usage = nil, nil
	if resp != want {
		t.Errorf("decoded %+v, want %+v", resp, want)
	}
	for _, ok := range []string{
		strings.Replace(good, `,"usage":{"prompt_tokens":1180,"completion_tokens":64,"cost_usd":"0.0091"}`, ``, 1),
		strings.Replace(good, `{"prompt_tokens":1180,"completion_tokens":64,"cost_usd":"0.0091"}`, `null`, 1),
	} {
		if _, err := DecodeResponse([]byte(ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}

	bad := map[string]string{
		"not JSON":          "pass",
		"empty":             "",
		"an array":          "[" + good + "]",
		"trailing value":    good + " {}",
		"trailing text":     good + " ok",
		"key missing":       strings.Replace(good, `"answer":"{}",`, ``, 1),
		"another key":       strings.Replace(good, `"answer":"{}"`, `"answer":"{}","verdict":"pass"`, 1),
		"key twice":         strings.Replace(good, `"answer":"{}"`, `"answer":"{}","answer":"x"`, 1),
		"answer an object":  strings.Replace(good, `"answer":"{}"`, `"answer":{}`, 1),
		"schema null":       strings.Replace(good, `"schema":"cairn.grade.response/1"`, `"schema":null`, 1),
		"judge a string":    strings.Replace(good, `{"name":"example-judge","version":"2026-12"}`, `"example-judge@2026-12"`, 1),
		"judge another key": strings.Replace(good, `"version":"2026-12"`, `"version":"2026-12","vendor":"x"`, 1),
		"tokens negative":   strings.Replace(good, `1180`, `-1`, 1),
		"tokens a fraction": strings.Replace(good, `1180`, `1.5`, 1),
		"cost a number":     strings.Replace(good, `"0.0091"`, `0.0091`, 1),
		"usage another key": strings.Replace(good, `"cost_usd"`, `"cost_eur"`, 1),
		"cached negative":   strings.Replace(good, `"completion_tokens":64`, `"completion_tokens":64,"cached_prompt_tokens":-1`, 1),
		"cached a fraction": strings.Replace(good, `"completion_tokens":64`, `"completion_tokens":64,"cached_prompt_tokens":1.5`, 1),
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeResponse([]byte(raw))
			rejected(t, err, CheckResponse)
			if got != (Response{}) {
				t.Errorf("a rejected response decoded to %+v", got)
			}
		})
	}
}

// The file form is the response with the item hash, prompt hash and run of
// the request copied beside it; each is required.
func TestDecodeResponseFile(t *testing.T) {
	good := `{"schema":"cairn.grade.response/1","criterion":"c","content_hash":"sha256:1","item_hash":"sha256:2",` +
		`"prompt_hash":"sha256:3","run":2,"judge":{"name":"example-judge","version":"2026-12"},"answer":"{}"}`
	resp, echo, err := DecodeResponseFile([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	want := Response{Schema: ResponseSchema, Criterion: "c", ContentHash: "sha256:1", Judge: Identity{Name: "example-judge", Version: "2026-12"}, Answer: "{}"}
	if resp != want || echo != (FileEcho{ItemHash: "sha256:2", PromptHash: "sha256:3", Run: 2}) {
		t.Errorf("decoded %+v %+v", resp, echo)
	}
	bad := map[string]string{
		"run missing":         strings.Replace(good, `"run":2,`, ``, 1),
		"item hash missing":   strings.Replace(good, `"item_hash":"sha256:2",`, ``, 1),
		"prompt hash missing": strings.Replace(good, `"prompt_hash":"sha256:3",`, ``, 1),
		"run zero":            strings.Replace(good, `"run":2`, `"run":0`, 1),
		"run negative":        strings.Replace(good, `"run":2`, `"run":-1`, 1),
		"run a fraction":      strings.Replace(good, `"run":2`, `"run":2.5`, 1),
		"run a string":        strings.Replace(good, `"run":2`, `"run":"2"`, 1),
		"item hash a number":  strings.Replace(good, `"sha256:2"`, `2`, 1),
		"another key":         strings.Replace(good, `"answer":"{}"`, `"answer":"{}","text":"x"`, 1),
		"judge malformed":     strings.Replace(good, `{"name":"example-judge","version":"2026-12"}`, `"x"`, 1),
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			got, echo, err := DecodeResponseFile([]byte(raw))
			rejected(t, err, CheckResponse)
			if got != (Response{}) || echo != (FileEcho{}) {
				t.Errorf("a rejected response decoded to %+v %+v", got, echo)
			}
		})
	}
	// The exec form, with no echo, is not a response file.
	if _, _, err := DecodeResponseFile([]byte(`{"schema":"cairn.grade.response/1","criterion":"c","content_hash":"sha256:1","judge":{"name":"j","version":"1"},"answer":"{}"}`)); err == nil {
		t.Error("an exec response was read as a response file")
	}
}

// A message never prints a response's text raw: a control character in it
// cannot reach a terminal.
func TestRejectionQuotesTheResponse(t *testing.T) {
	req := rotaRequest(t)
	resp := answer(req, Answer{Quote: "", Reason: "r", Verdict: Verdict("\x1b[2J" + strings.Repeat("x", 200))})
	_, err := Validate(req, resp, "")
	rejected(t, err, CheckVerdict)
	if strings.Contains(err.Error(), "\x1b") || len(err.Error()) > 200 {
		t.Errorf("message %q", err)
	}
}
