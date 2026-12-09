// Package rule runs the deterministic checks of a contract over one document
// of a corpus.
//
// Prepare turns every rule, section, metadata field and header item of every
// type's merged contract into a Rule, and adds the relationship rules the
// model implies (broken-link, ambiguous-link, hierarchy-upward,
// missing-derivation). A parameter a rule type does not know, a value of the
// wrong kind or a section id that names nothing is an error naming the file,
// the line and the key, raised then and not when a document is checked.
//
// The seven rule types are header, section, pattern, field, link, unique and
// exec. A Rule reads a *corpus.Document and the *corpus.Index and nothing
// else: it never reads state, so a result cannot depend on what was attested.
// An exec rule runs the command its item names, with the repository root as
// the working directory, no shell and a minimal environment; a command that
// cannot run, times out or answers with something other than a response is
// one exec-failed finding at the rule's bar, so the gate fails closed.
//
// Set.Check runs the rules of a document's type at a bar and below, and the
// advisory ones, and returns the findings grouped by layer: universal, each
// pack, tier, type, relationships.
//
// The package imports contract, corpus, finding, hash, markdown and model. It
// must not import state, drift, bar or judge.
//
// See docs/architecture.md#rule-types and
// docs/architecture.md#7-check-runner-rule-types-findings-and-ci.
package rule
