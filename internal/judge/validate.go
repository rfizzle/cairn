package judge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/markdown"
)

// The checks a response can fail, each named in its Rejection.
const (
	CheckResponse = "response" // not one JSON object with the response's keys
	CheckSchema   = "schema"   // not ResponseSchema
	CheckIdentity = "identity" // judge not name and version, each without "/", "@" or whitespace
	CheckPin      = "pin"      // judge not the configured one
	CheckEcho     = "echo"     // criterion or content hash not the request's
	CheckUsage    = "usage"    // a negative count or a cost that is not a decimal
	CheckAnswer   = "answer"   // the answer is not one JSON object with quote, reason and verdict
	CheckVerdict  = "verdict"  // not pass, fail or unknown
)

// Why a verdict is read as Unknown rather than as the judge gave it.
const (
	DemotedNoQuote  = "a pass needs a quote"
	DemotedNotFound = "the quote is not in the document"
	DemotedShort    = "the quote is too short to support a pass"
)

// MinQuote is the fewest characters, after markdown.Quotable, a quote must
// have to support a pass. A shorter one ("yes", a heading word) is found in
// almost any document and shows nothing, so for a pass it is treated as not
// found. A fail is not held to it: an absence has little to quote.
const MinQuote = 12

// maxIdentity is the longest name or version accepted, in characters.
const maxIdentity = 100

// Rejection is a response Validate refuses: nothing from it may be stored.
// Check is one of the Check constants; Detail says what was found, with any
// text from the response quoted and shortened.
type Rejection struct {
	Check  string
	Detail string
}

func (r *Rejection) Error() string {
	return "judge response rejected (" + r.Check + "): " + r.Detail
}

func reject(check, format string, args ...any) error {
	return &Rejection{Check: check, Detail: fmt.Sprintf(format, args...)}
}

// Result is a response that passed every check: what may be stored, and what
// is printed. It names everything a stored verdict is keyed by (see Key) and
// the criterion it is for, so the writer records one verdict and one history
// event per criterion.
type Result struct {
	Criterion   string // the criterion id, as requested and echoed
	ContentHash string
	ItemHash    string
	PromptHash  string
	Run         int
	Transport   string  // what carried the response, from Response.Transport
	Judge       string  // name@version
	Verdict     Verdict // after the quote check: what is stored
	Answered    Verdict // as the judge gave it
	Demoted     string  // why Verdict is not Answered, one of the Demoted constants; "" when it is
	Quote       string  // the quote after markdown.Quotable, found in the text sent; "" when none was found
	Cut         int     // the length of the quote before it was cut to MaxQuote, in characters; 0 when it was not cut
	Unfound     string  // the quote that was not found, after markdown.Normalize so it prints as given, or the cut quote when it was cut; for printing only
	Reason      string  // as the judge gave it, printed whole
	Note        string  // Reason as stored: one line, at most MaxReason characters
	Usage       Usage
}

// Validate checks resp against the request it answers and returns what may
// be stored. pin is the configured judge, name@version, or "" when none is
// configured. A response whose Transport the caller left empty is an error.
// The checks run in this order, and the first that fails rejects
// the response:
//
//  1. the schema is ResponseSchema;
//  2. the judge is a name and a version, each without "/", "@", whitespace or
//     control characters, and at most maxIdentity characters;
//  3. when pin is set, the judge is pin;
//  4. the criterion and the content hash echo the request's;
//  5. usage, when present, has no negative count and a decimal cost;
//  6. the answer is one JSON object, alone or in one Markdown code fence,
//     whose keys are exactly quote, reason and verdict, each a string;
//  7. the verdict is pass, fail or unknown;
//
// No response is rejected for the length of its quote: one over MaxQuote
// characters after markdown.Quotable is cut at the last word boundary at or
// under MaxQuote, before it is looked for, and Result.Cut says how long it was.
// Then the quote is looked for, after markdown.Quotable, both in the text
// the request sent, after markdown.Quotable, and in req.Quotable, the text
// the reading commands search: found means found in both, so the judge saw
// it and every later read finds it again. Inline markup the quote leaves out
// or keeps (emphasis, code ticks, a link's syntax) does not decide it. A pass with no quote, a pass whose quote is
// shorter than MinQuote, and a pass or fail whose quote is not found, is read
// as Unknown, never as pass; a fail with no quote
// stands, as an absence has nothing to quote. Text the prompt did not carry,
// an HTML comment among it, is never found. A reason is cut, never rejected.
//
// See docs/architecture.md#the-request-and-the-response.
func Validate(req Request, resp Response, pin string) (Result, error) {
	if resp.Transport == "" {
		// A caller's mistake, not the judge's: no Rejection.
		return Result{}, errors.New("judge: a response with no transport named")
	}
	if resp.Schema != ResponseSchema {
		return Result{}, reject(CheckSchema, "schema %s, want %s", clip(resp.Schema), ResponseSchema)
	}
	if err := checkIdentity(resp.Judge); err != nil {
		return Result{}, err
	}
	id := resp.Judge.String()
	if pin != "" && id != pin {
		return Result{}, reject(CheckPin, "judge %s, but the model file pins %s", clip(id), pin)
	}
	if resp.Criterion != req.Criterion.ID {
		return Result{}, reject(CheckEcho, "criterion %s, but the request asked %s", clip(resp.Criterion), req.Criterion.ID)
	}
	if resp.ContentHash != req.Doc.ContentHash {
		return Result{}, reject(CheckEcho, "content hash %s, but the request sent %s", clip(resp.ContentHash), req.Doc.ContentHash)
	}
	var usage Usage
	if resp.Usage != nil {
		usage = *resp.Usage
		if usage.PromptTokens < 0 || usage.CompletionTokens < 0 {
			return Result{}, reject(CheckUsage, "a negative token count")
		}
		if usage.CachedPromptTokens < 0 {
			return Result{}, reject(CheckUsage, "a negative token count")
		}
		if usage.CachedPromptTokens > usage.PromptTokens {
			return Result{}, reject(CheckUsage, "cached_prompt_tokens %d is more than prompt_tokens %d", usage.CachedPromptTokens, usage.PromptTokens)
		}
		if usage.CostUSD != "" && !decimal(usage.CostUSD) {
			return Result{}, reject(CheckUsage, "cost_usd %s is not a decimal", clip(usage.CostUSD))
		}
	}
	a, err := ParseAnswer(resp.Answer)
	if err != nil {
		return Result{}, err
	}
	switch a.Verdict {
	case Pass, Fail, Unknown:
	default:
		return Result{}, reject(CheckVerdict, "verdict %s is not pass, fail or unknown", clip(string(a.Verdict)))
	}
	quote, cut := cutQuote(markdown.Quotable(a.Quote))
	r := Result{
		Criterion: req.Criterion.ID, ContentHash: req.Doc.ContentHash, ItemHash: req.Criterion.ItemHash,
		PromptHash: req.PromptHash, Run: req.Run, Transport: resp.Transport,
		Judge: id, Verdict: a.Verdict, Answered: a.Verdict, Quote: quote, Cut: cut, Reason: a.Reason, Note: Note(a.Reason), Usage: usage}
	switch {
	case quote == "" && a.Verdict == Pass:
		r.Verdict, r.Demoted = Unknown, DemotedNoQuote
	case a.Verdict == Pass && utf8.RuneCountInString(quote) < MinQuote:
		r.Quote, r.Unfound = "", unfound(a.Quote, quote, cut)
		r.Verdict, r.Demoted = Unknown, DemotedShort
	case quote != "" && (!strings.Contains(markdown.Quotable(req.Text), quote) || !strings.Contains(req.Quotable, quote)):
		r.Quote, r.Unfound = "", unfound(a.Quote, quote, cut)
		if a.Verdict != Unknown {
			r.Verdict, r.Demoted = Unknown, DemotedNotFound
		}
	}
	return r, nil
}

// cutQuote returns quote cut to at most MaxQuote characters, at the last word
// boundary at or under the limit, and the length before the cut; the length is
// 0 when nothing was cut. A quote with no space in its first MaxQuote
// characters is cut at MaxQuote. The cut is a prefix of the quote with its
// trailing space dropped.
//
// A prefix is safe to check in place of the whole. A quote that is a substring
// of a text has every prefix a substring of it, so a quote found whole is found
// cut, on this read and every later one. A cut quote that is found stores text
// that is in the document, never the invented tail. The one thing a cut changes
// is that a quote whose first MaxQuote characters are real and whose rest is not
// is now found, and what is stored is the real part.
func cutQuote(quote string) (cut string, was int) {
	n := utf8.RuneCountInString(quote)
	if n <= MaxQuote {
		return quote, 0
	}
	r := []rune(quote)
	end := MaxQuote
	if r[MaxQuote] != ' ' {
		// The limit falls inside a word: back up to the space before it.
		for end > 0 && r[end-1] != ' ' {
			end--
		}
		if end == 0 {
			end = MaxQuote
		}
	}
	return strings.TrimRight(string(r[:end]), " "), n
}

// unfound is the quote a result prints as not found: the quote as given after
// markdown.Normalize, or, when it was cut, the cut quote, which is the text
// that was looked for.
func unfound(given, quote string, cut int) string {
	if cut > 0 {
		return quote
	}
	return markdown.Normalize(given)
}

// Key is the key the verdict is stored under:
// <content_hash>/<item_hash>/<prompt_hash>/<judge>/<run>.
//
// See docs/architecture.md#cache.
func (r Result) Key() string {
	return r.ContentHash + "/" + r.ItemHash + "/" + r.PromptHash + "/" + r.Judge + "/" + strconv.Itoa(r.Run)
}

// Note is a reason as a state file keeps it: whitespace collapsed to one
// line and cut at MaxReason characters.
func Note(reason string) string {
	s := strings.Join(strings.Fields(reason), " ")
	if r := []rune(s); len(r) > MaxReason {
		s = string(r[:MaxReason])
	}
	return s
}

// ParseAnswer reads the model's output: one JSON object, alone or inside one
// Markdown code fence, with exactly the keys quote, reason and verdict, each
// a string, none repeated. Anything else is a Rejection naming CheckAnswer.
// The verdict is not checked here.
func ParseAnswer(text string) (Answer, error) {
	body := unfence(strings.TrimSpace(text))
	fields, err := object([]byte(body), []string{"quote", "reason", "verdict"}, nil)
	if err != nil {
		return Answer{}, reject(CheckAnswer, "%v", err)
	}
	var a Answer
	var verdict string
	if err := decodeStrings(fields, []string{"quote", "reason", "verdict"}, &a.Quote, &a.Reason, &verdict); err != nil {
		return Answer{}, reject(CheckAnswer, "%v", err)
	}
	a.Verdict = Verdict(verdict)
	return a, nil
}

// decodeStrings decodes the string under each key into the matching
// destination, in order, naming the first key that is not a string.
func decodeStrings(fields map[string]json.RawMessage, keys []string, dst ...*string) error {
	for i, key := range keys {
		s, err := jsonString(fields[key])
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		*dst[i] = s
	}
	return nil
}

// DecodeResponse reads a response as a transport receives it: one JSON object
// with exactly the keys schema, criterion, content_hash, judge and answer,
// and optionally usage; judge with exactly name and version; usage null or
// with any of prompt_tokens, completion_tokens, cached_prompt_tokens and
// cost_usd. No key may repeat and
// nothing may follow the object. Anything else is a Rejection naming
// CheckResponse. The values are checked by Validate.
func DecodeResponse(raw []byte) (Response, error) {
	fields, err := object(raw, []string{"schema", "criterion", "content_hash", "judge", "answer"}, []string{"usage"})
	if err != nil {
		return Response{}, reject(CheckResponse, "%v", err)
	}
	return responseOf(fields)
}

// DecodeResponseFile reads a response as the file transport receives it: the
// keys of DecodeResponse and, required too, item_hash, prompt_hash and run,
// copied from the request file it answers. The response it returns has no
// Transport: the caller sets TransportFile. The echo is what the caller
// matches against a request it builds itself; nothing in it is stored.
// Anything malformed is a Rejection naming CheckResponse.
func DecodeResponseFile(raw []byte) (Response, FileEcho, error) {
	fields, err := object(raw, []string{"schema", "criterion", "content_hash", "item_hash", "prompt_hash", "run", "judge", "answer"}, []string{"usage"})
	if err != nil {
		return Response{}, FileEcho{}, reject(CheckResponse, "%v", err)
	}
	var echo FileEcho
	if err := decodeStrings(fields, []string{"item_hash", "prompt_hash"}, &echo.ItemHash, &echo.PromptHash); err != nil {
		return Response{}, FileEcho{}, reject(CheckResponse, "%v", err)
	}
	if v := fields["run"]; len(v) == 0 || v[0] < '1' || v[0] > '9' || json.Unmarshal(v, &echo.Run) != nil || echo.Run < 1 {
		return Response{}, FileEcho{}, reject(CheckResponse, "run: expected a whole number from 1")
	}
	resp, err := responseOf(fields)
	if err != nil {
		return Response{}, FileEcho{}, err
	}
	return resp, echo, nil
}

// responseOf decodes the keys a response holds under every transport.
func responseOf(fields map[string]json.RawMessage) (Response, error) {
	var resp Response
	if err := decodeStrings(fields, []string{"schema", "criterion", "content_hash", "answer"}, &resp.Schema, &resp.Criterion, &resp.ContentHash, &resp.Answer); err != nil {
		return Response{}, reject(CheckResponse, "%v", err)
	}
	judge, err := object(fields["judge"], []string{"name", "version"}, nil)
	if err == nil {
		err = decodeStrings(judge, []string{"name", "version"}, &resp.Judge.Name, &resp.Judge.Version)
	}
	if err != nil {
		return Response{}, reject(CheckResponse, "judge: %v", err)
	}
	if raw, ok := fields["usage"]; ok && string(raw) != "null" {
		u, err := decodeUsage(raw)
		if err != nil {
			return Response{}, reject(CheckResponse, "usage: %v", err)
		}
		resp.Usage = &u
	}
	return resp, nil
}

func decodeUsage(raw json.RawMessage) (Usage, error) {
	fields, err := object(raw, nil, []string{"prompt_tokens", "completion_tokens", "cached_prompt_tokens", "cost_usd"})
	if err != nil {
		return Usage{}, err
	}
	var u Usage
	counts := []struct {
		key string
		dst *int
	}{{"prompt_tokens", &u.PromptTokens}, {"completion_tokens", &u.CompletionTokens}, {"cached_prompt_tokens", &u.CachedPromptTokens}}
	for _, c := range counts {
		v, ok := fields[c.key]
		if !ok {
			continue
		}
		if len(v) == 0 || v[0] < '0' || v[0] > '9' || json.Unmarshal(v, c.dst) != nil {
			return Usage{}, fmt.Errorf("%s: expected a whole number", c.key)
		}
	}
	if v, ok := fields["cost_usd"]; ok {
		if u.CostUSD, err = jsonString(v); err != nil {
			return Usage{}, fmt.Errorf("cost_usd: %w", err)
		}
	}
	return u, nil
}

// object reads raw as exactly one JSON object whose keys are every one of
// required and any of optional, none twice, with nothing after it, and
// returns each value undecoded.
func object(raw []byte, required, optional []string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	allowed := map[string]bool{}
	for _, k := range append(append([]string{}, required...), optional...) {
		allowed[k] = true
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, errors.New("not a JSON object")
		}
		key, _ := tok.(string)
		if !allowed[key] {
			return nil, fmt.Errorf("unexpected key %s", clip(key))
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("key %s given twice", key)
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, errors.New("not a JSON object")
		}
		out[key] = v
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, errors.New("not a JSON object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON value")
	}
	for _, k := range required {
		if _, ok := out[k]; !ok {
			return nil, fmt.Errorf("missing key %s", k)
		}
	}
	return out, nil
}

// jsonString decodes a JSON string; null and every other type are refused.
func jsonString(v json.RawMessage) (string, error) {
	var s string
	if len(v) == 0 || v[0] != '"' || json.Unmarshal(v, &s) != nil {
		return "", errors.New("expected a string")
	}
	return s, nil
}

// unfence returns the inside of one Markdown code fence that is the whole of
// s, its info string dropped, or s when s is not fenced.
func unfence(s string) string {
	if !strings.HasPrefix(s, "```") || !strings.HasSuffix(s, "```") || len(s) < 6 {
		return s
	}
	first, rest, ok := strings.Cut(s, "\n")
	if !ok || strings.Contains(strings.TrimPrefix(first, "```"), "`") {
		return s
	}
	body := strings.TrimSuffix(rest, "```")
	if strings.Contains(body, "```") {
		return s
	}
	return strings.TrimSpace(body)
}

func checkIdentity(id Identity) error {
	for _, part := range []struct{ what, v string }{{"name", id.Name}, {"version", id.Version}} {
		switch {
		case part.v == "":
			return reject(CheckIdentity, "the judge has no %s", part.what)
		case utf8.RuneCountInString(part.v) > maxIdentity:
			return reject(CheckIdentity, "the judge's %s is longer than %d characters", part.what, maxIdentity)
		case strings.ContainsFunc(part.v, func(r rune) bool {
			return r == '/' || r == '@' || unicode.IsSpace(r) || !unicode.IsPrint(r)
		}):
			return reject(CheckIdentity, "the judge's %s %s holds \"/\", \"@\", whitespace or a control character", part.what, clip(part.v))
		}
	}
	return nil
}

// decimal says whether s is digits, optionally with a point and more digits.
func decimal(s string) bool {
	whole, frac, point := strings.Cut(s, ".")
	digits := func(t string) bool {
		return t != "" && strings.Trim(t, "0123456789") == ""
	}
	return digits(whole) && (!point || digits(frac))
}

// clip quotes untrusted text for a message: escaped, and cut at 60
// characters.
func clip(s string) string {
	if r := []rune(s); len(r) > 60 {
		return fmt.Sprintf("%q…", string(r[:60]))
	}
	return fmt.Sprintf("%q", s)
}
