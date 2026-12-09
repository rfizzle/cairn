package cli

import (
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/judge"
)

// bar may not import judge, so each holds its own minimum quote: a pass
// judge stores must not read as unknown, and one written by hand shorter
// than judge would store must not read as a pass.
func TestBarAndJudgeHoldOneMinimumQuote(t *testing.T) {
	if bar.MinQuote != judge.MinQuote {
		t.Errorf("bar.MinQuote = %d, judge.MinQuote = %d: change both", bar.MinQuote, judge.MinQuote)
	}
}
