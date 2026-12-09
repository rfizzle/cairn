// Package bar decides whether a document meets a bar and records the
// decisions that change what it has met: attesting, tolerating and lowering.
//
// A bar passes with no finding of a rule or criterion at that bar or a lower
// one, apart from the findings a tolerance covers. Advisory findings never
// count. A criterion is read from the grade for the current content; with no
// grade it is "not graded" and fails the bar with the fix to grade it.
//
// Attest records an attestation when the bar passes, with the item hash of
// every rule and criterion it covers. A tolerance is a finding count per rule,
// recorded at the actual count: it may shrink and never rise while the rule is
// unchanged. Only a rule of the document's contract can be tolerated: never a
// criterion, drift, or a check that could not run. Lower takes a met bar down
// with a name and a reason and writes a history entry.
//
// The package takes plain data: the findings the rule runner returned, the
// state file, the contract items and the grades. It imports contract, finding,
// hash and state and must not import gitx, rule, corpus, cli or judge, so a
// verdict cannot depend on how the data was found.
//
// See docs/architecture.md#5-bars-attestation-and-the-ratchet.
package bar
