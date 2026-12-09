# Report: Standards/Code Review.md

## Identity

| Field | Value |
|-------|-------|
| Type | standard (matched: directory "Standards") |
| Tier | canonical |
| Tracked | yes |
| Retired | no |

## Bar

Bar met: none   (target substance, standing none)

## Score

4 criteria not graded; 97% of the graded weight met (46 of 47); 16 of 17 items met, up to substance

- every blocking item met: no (4 not graded)
- 4 criteria not graded, left out of the share
- weights: blocking item 3, advisory item 1
- to raise it, fix in this order:

1. paragraph-length [universal]   weight 1, 1 finding   fix: split the paragraph

## Findings at every bar

### structure: PASS

Nothing stands at this bar.

### substance: FAIL

- **FAIL** `single-purpose` [universal]
  - not graded
  - fix: run cairn grade "Standards/Code Review.md"
- **FAIL** `reusable` [tier:canonical]
  - not graded
  - fix: run cairn grade "Standards/Code Review.md"
- **FAIL** `value-derivation` [type:standard]
  - not graded
  - fix: run cairn grade "Standards/Code Review.md"
- **FAIL** `prescriptive-precision` [type:standard]
  - not graded
  - fix: run cairn grade "Standards/Code Review.md"

### Advisory

- **note** `paragraph-length` "Review Turnaround", line 58 [universal]
  - Split a paragraph of more than 100 words. The paragraph has 112 words, over 100.
  - fix: split the paragraph

## Tolerances

None.

## Criteria not graded

| Criterion | Bar | Question | Status |
|-----------|-----|----------|--------|
| single-purpose | substance | Does the document answer one question, and say which in its first paragraph? | not graded |
| reusable | substance | Could a team that did not write this document apply it as written? | not graded |
| value-derivation | substance | Does every rule trace to a value, and does every value named link to a Values page? | not graded |
| prescriptive-precision | substance | Would two teams reading the requirements make the same choices without talking to each other? | not graded |

## Cites

- `Glossary/Glossary.md` (derives: Scope, How a review runs, What a reviewer checks, Requirements)
- `Standards/Release Process.md` (derives: Scope, Exceptions)
- `Standards/Testing.md` (derives: Scope, What a reviewer checks, Exceptions)
- `Values/Own What You Ship.md` (derives: Values, What a reviewer checks)
- `Values/Small Reversible Changes.md` (derives: Values, What a reviewer checks, Requirements)

## Cited by

- `Decisions/Pin Dependencies By Digest.md` (derives: Decision)
- `Proposals/Adopt Trunk-Based Development.md` (derives: Motivation)
- `Proposals/Introduce a Review Rota.md` (derives: Motivation)
- `Runbooks/Restore a Database Backup.md` (derives: After the restore)
- `Standards/Release Process.md` (derives: Requirements)
- `Standards/Testing.md` (related: Related)

## History

None.
