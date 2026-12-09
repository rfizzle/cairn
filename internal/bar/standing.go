package bar

// Position is where the highest bar a document has met sits against the bar
// its type aims for. It is a word, never a number.
type Position string

// The positions Standing returns.
const (
	// StandingNone: the document has met no bar, or the target is not a bar.
	StandingNone Position = "none"
	// StandingBelow: the document has met a bar, but a lower one than the target.
	StandingBelow Position = "below"
	// StandingMet: the highest bar met is the target.
	StandingMet Position = "met"
	// StandingAbove: the highest bar met is higher than the target.
	StandingAbove Position = "above"
)

// Standing compares met, the highest bar a document has met, with target, the
// bar its type aims for. bars are the bar names of the model, lowest first. An
// empty met or None means no bar is met; a met or target that is not in bars
// gives StandingNone. It reads no state and decides no verdict: the caller
// passes the bar its state file records. It holds no output formatting.
//
// See docs/architecture.md#5-bars-attestation-and-the-ratchet.
func Standing(bars []string, target, met string) Position {
	t, m := rank(bars, target), rank(bars, met)
	switch {
	case t < 0 || m < 0:
		return StandingNone
	case m < t:
		return StandingBelow
	case m == t:
		return StandingMet
	}
	return StandingAbove
}
