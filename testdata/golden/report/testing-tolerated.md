# Report: Standards/Testing.md

## Identity

| Field | Value |
|-------|-------|
| Type | standard (matched: directory "Standards") |
| Tier | canonical |
| Tracked | yes |
| Retired | no |

## Bar

Bar met: structure   (target substance, standing below)

- structure on 2026-12-09 by Platform Team (current content)

## Score

4 criteria not graded; 93% of the graded weight met (44 of 47); 16 of 17 items met, up to substance

- every blocking item met: no (1 failing, 4 not graded)
- 4 criteria not graded, left out of the share
- weights: blocking item 3, advisory item 1
- to raise it, fix in this order:

1. placeholder [universal]   weight 3, 2 findings   fix: remove or rewrite the matched text

## Findings at every bar

### structure: PASS

- **tolerated** `placeholder` "Scope", line 14 [universal]
  - Replace the placeholder with the content, or remove it. Found "TODO".
  - fix: remove or rewrite the matched text
- **tolerated** `placeholder` "Scope", line 16 [universal]
  - Replace the placeholder with the content, or remove it. Found "TODO".
  - fix: remove or rewrite the matched text

### substance: FAIL

- **FAIL** `single-purpose` [universal]
  - not graded
  - fix: run cairn grade "Standards/Testing.md"
- **FAIL** `reusable` [tier:canonical]
  - not graded
  - fix: run cairn grade "Standards/Testing.md"
- **FAIL** `value-derivation` [type:standard]
  - not graded
  - fix: run cairn grade "Standards/Testing.md"
- **FAIL** `prescriptive-precision` [type:standard]
  - not graded
  - fix: run cairn grade "Standards/Testing.md"

## Tolerances

| Rule | Bar | Accepted | Reason | By | Date |
|------|-----|----------|--------|----|------|
| placeholder | structure | 2 | owners named next quarter | Platform Team | 2026-12-09 |

## Criteria not graded

| Criterion | Bar | Question | Status |
|-----------|-----|----------|--------|
| single-purpose | substance | Does the document answer one question, and say which in its first paragraph? | not graded |
| reusable | substance | Could a team that did not write this document apply it as written? | not graded |
| value-derivation | substance | Does every rule trace to a value, and does every value named link to a Values page? | not graded |
| prescriptive-precision | substance | Would two teams reading the requirements make the same choices without talking to each other? | not graded |

## Cites

- `Standards/Code Review.md` (related: Related)
- `Standards/Release Process.md` (related: Related)
- `Values/Own What You Ship.md` (derives: Values)
- `Values/Small Reversible Changes.md` (derives: Values)

## Cited by

- `Standards/Code Review.md` (derives: Scope, What a reviewer checks, Exceptions)
- `Standards/Release Process.md` (related: Related)

## History

| Date | Event | Bar | By | Reason |
|------|-------|-----|----|--------|
| 2026-12-09 | attest | structure | Platform Team | owners named next quarter |
