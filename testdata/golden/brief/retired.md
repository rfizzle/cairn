Document Standards/Testing.md: type standard (matched: directory "Standards"); retired, no rule runs on it

# Brief: standard

Rules for one topic that every team follows. Each rule traces to a Value with a link. Each rule carries MUST, SHOULD, or MAY and concrete parameters. A reader can apply it without asking the author.

## Where it goes

- Tier: canonical. A link may target a document of tier foundational or canonical; glossary documents are exempt.
- Matched by: directory "Standards"
- New document: file Standards/{Title}.md, title "Standard: {Title}", template Templates/standard.md

## Answer before writing

- What does this govern?
- What problem does standardising it solve?

## Required sections

- scope: "Purpose and Scope" or "Scope" [structure]
- values: "Values" or "Why"; every link here is a derivation; authoritative: a change here makes dependents suspect [structure]
- requirements: "Requirements" or "Rules"; authoritative: a change here makes dependents suspect [structure]

## Metadata

- version: required, matches `^\d+\.\d+$` [structure]
- last_updated: required, format YYYY-MM-DD [structure]

## Must reference

- A value, linked from a body section [structure]

## Must not

- Link to a document of a later tier: applied [structure]
- Contain `\b(TODO|TBD|FIXME)\b`: Replace the placeholder with the content, or remove it. [structure]
- Contain `\[\[`: Link by document id, not by title. [advisory]

## Criteria

- single-purpose [substance]: Does the document answer one question, and say which in its first paragraph? Passes when: The first paragraph names the one question; every section serves it.
- reusable [substance]: Could a team that did not write this document apply it as written? Passes when: Terms are defined or linked, and no step relies on knowledge of one team.
- value-derivation [substance]: Does every rule trace to a value, and does every value named link to a Values page? Passes when: Each rule names the value it follows; each value links a Values page; the chain can be followed in both directions.
- prescriptive-precision [substance]: Would two teams reading the requirements make the same choices without talking to each other? Passes when: Requirement levels are explicit and parameters are concrete (intervals, sizes, scopes). Conditions for SHOULD deviations are stated.

## Other rules

- empty-section [structure]: A section needs a body.
- paragraph-length [advisory]: Split a paragraph of more than 100 words.
- id-header-format [structure]: An Id header must be a number.
- owner-required [structure]: Every document names its owner.
- banned-terms [structure]: The document uses a term the handbook's term list bans.
- requirement-level-case [structure]: Write requirement levels in capitals: MUST, SHOULD, MAY.

## Bars, lowest first

- structure: Metadata, required sections, links resolve, tier direction, must-reference.
- substance: Structure, plus every pass/fail criterion passes, plus no unresolved drift.
