package judge

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/markdown"
)

// passage is n words of six characters ("w0001 "), the last without its
// space: 6n-1 characters. Every word differs, so a prefix is found in one
// place only.
func passage(n int) string {
	words := make([]string, n)
	for i := range words {
		words[i] = fmt.Sprintf("w%04d", i+1)
	}
	return strings.Join(words, " ")
}

// cutRequest is a request on a document of one long passage.
func cutRequest(t *testing.T, text string) Request {
	t.Helper()
	req, err := NewRequest(rotaDoc, "# Long\n\n"+text+"\n", motivation, 1)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func validateQuote(t *testing.T, req Request, quote string, v Verdict) Result {
	t.Helper()
	r, err := Validate(req, answer(req, Answer{Quote: quote, Reason: "r", Verdict: v}), "")
	if err != nil {
		t.Fatalf("a quote of %d characters was rejected: %v", utf8.RuneCountInString(quote), err)
	}
	return r
}

// A quote over MaxQuote that is in the text is stored as its first characters
// up to a word boundary, the verdict stands, and Cut holds the length before.
func TestValidateCutsAnOverLongQuoteThatIsFound(t *testing.T) {
	whole := passage(107) // 641 characters
	n := utf8.RuneCountInString(whole)
	if n <= MaxQuote {
		t.Fatalf("setup: %d characters", n)
	}
	req := cutRequest(t, whole+" and the rest of the paragraph.")
	for _, v := range []Verdict{Pass, Fail} {
		r := validateQuote(t, req, whole, v)
		if r.Verdict != v || r.Demoted != "" {
			t.Errorf("%s: verdict %s, demoted %q", v, r.Verdict, r.Demoted)
		}
		if r.Cut != n {
			t.Errorf("%s: Cut = %d, want %d", v, r.Cut, n)
		}
		got := utf8.RuneCountInString(r.Quote)
		if got > MaxQuote || got < MaxQuote-6 {
			t.Errorf("%s: stored %d characters, want the last word boundary at or under %d", v, got, MaxQuote)
		}
		if !strings.HasPrefix(whole, r.Quote) || !strings.HasPrefix(whole[len(r.Quote):], " ") {
			t.Errorf("%s: the stored quote %q is not the whole cut at a word boundary", v, r.Quote)
		}
		if !strings.Contains(req.Quotable, r.Quote) {
			t.Errorf("%s: the stored quote is not found in the text every reader searches", v)
		}
	}
}

// The limit falls where it falls: on a space, inside a word, in a word longer
// than the limit, and among multibyte characters.
func TestCutQuote(t *testing.T) {
	word := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name, quote string
		want        string // "" when the quote is not cut
		cut         int
	}{
		{"at the limit", word(MaxQuote), "", 0},
		{"one over, one word", word(MaxQuote + 1), word(MaxQuote), MaxQuote + 1},
		{"a space just after the limit", word(MaxQuote) + " " + word(5), word(MaxQuote), MaxQuote + 6},
		{"a space just before the limit", word(599) + " " + word(5), word(599), 605},
		{"inside a word", word(300) + " " + word(400), word(300), 701},
		{"the limit is the first character of a word", word(599) + " b" + word(20), word(599), 621},
		{"one word, over", word(900), word(MaxQuote), 900},
		{"multibyte", strings.Repeat("é", 400) + " " + strings.Repeat("é", 400), strings.Repeat("é", 400), 801},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, was := cutQuote(c.quote)
			want := c.want
			if want == "" {
				want = c.quote
			}
			if got != want || was != c.cut {
				t.Errorf("cutQuote = %d characters, cut from %d; want %d characters, cut from %d", utf8.RuneCountInString(got), was, utf8.RuneCountInString(want), c.cut)
			}
			if !utf8.ValidString(got) || utf8.RuneCountInString(got) > MaxQuote || strings.HasSuffix(got, " ") {
				t.Errorf("the cut quote is malformed: %d characters, valid %v", utf8.RuneCountInString(got), utf8.ValidString(got))
			}
		})
	}
}

// A quote whose first characters are not in the text is not found, cut or not:
// it reads unknown as any unfound quote does, and stores no quote.
func TestValidateReadsACutQuoteThatIsNotFoundAsUnknown(t *testing.T) {
	req := cutRequest(t, passage(120))
	invented := "wXXXX " + passage(110) // the first words are not in the text
	for _, v := range []Verdict{Pass, Fail} {
		r := validateQuote(t, req, invented, v)
		if r.Verdict != Unknown || r.Demoted != DemotedNotFound || r.Quote != "" || r.Unfound == "" {
			t.Errorf("%s: verdict %s, demoted %q, quote %q, unfound %q", v, r.Verdict, r.Demoted, r.Quote, r.Unfound)
		}
		if r.Cut == 0 {
			t.Errorf("%s: the quote was not cut", v)
		}
		if n := utf8.RuneCountInString(r.Unfound); n == 0 || n > MaxQuote {
			t.Errorf("%s: the unfound quote printed is %d characters, want the cut quote that was checked", v, n)
		}
	}
}

// The cut is a prefix of the quote, so it cannot make a quote found that has
// no real beginning, and it makes none found that is not already real up to the
// limit. Whole found implies cut found. Where the whole is not found because of
// words past the limit only, the cut is found and what is stored is real text:
// the document holds every character stored.
func TestValidateCutIsAPrefixOfWhatItChecks(t *testing.T) {
	text := passage(120)
	req := cutRequest(t, text)
	long := passage(110)
	cases := []struct {
		name, quote string
		wholeFound  bool
		cutFound    bool
	}{
		{"real throughout", long, true, true},
		{"real up to the limit, invented after", passage(100) + " wZZZZ " + passage(10), false, true},
		{"invented at the start", "wZZZZ " + long, false, false},
		{"invented inside the kept part", passage(50) + " wZZZZ " + passage(60), false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wholeFound := strings.Contains(req.Quotable, markdown.Quotable(c.quote))
			if wholeFound != c.wholeFound {
				t.Fatalf("setup: whole found %v, want %v", wholeFound, c.wholeFound)
			}
			r := validateQuote(t, req, c.quote, Pass)
			if found := r.Verdict == Pass; found != c.cutFound {
				t.Errorf("cut found %v, want %v (demoted %q)", found, c.cutFound, r.Demoted)
			}
			if wholeFound && r.Verdict != Pass {
				t.Errorf("a quote found whole was not found cut")
			}
			if r.Verdict == Pass && !strings.Contains(req.Quotable, r.Quote) {
				t.Errorf("a quote stored as found is not in the text: %q", r.Quote)
			}
		})
	}
}

// No response is rejected for the length of its quote.
func TestValidateDoesNotRejectALongQuote(t *testing.T) {
	req := cutRequest(t, passage(120))
	for _, n := range []int{101, 120, 5000} {
		r := validateQuote(t, req, passage(n), Pass)
		if utf8.RuneCountInString(r.Quote) > MaxQuote {
			t.Errorf("%d words: stored %d characters", n, utf8.RuneCountInString(r.Quote))
		}
	}
	// A quote of nothing but a long unbroken run is cut hard and read as not
	// found.
	r := validateQuote(t, req, strings.Repeat("x", 3000), Pass)
	if r.Verdict != Unknown || r.Cut != 3000 {
		t.Errorf("verdict %s, cut %d", r.Verdict, r.Cut)
	}
}
