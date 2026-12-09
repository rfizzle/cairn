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

98% of the weight met (58 of 59); 20 of 21 items met, up to substance

- every blocking item met: yes
- 1 criterion not applicable, left out of the share
- weights: blocking item 3, advisory item 1
- to raise it, fix in this order:

1. paragraph-length [universal]   weight 1, 1 finding   fix: split the paragraph

## Findings at every bar

### structure: PASS

Nothing stands at this bar.

### substance: PASS

Nothing stands at this bar.

### Advisory

- **note** `paragraph-length` "Review Turnaround", line 58 [universal]
  - Split a paragraph of more than 100 words. The paragraph has 112 words, over 100.
  - fix: split the paragraph

## Tolerances

None.

## Criteria not graded

None.

## Criteria not applicable

| Criterion | Bar | Question | Reason |
|-----------|-----|----------|--------|
| citation-form | substance | Does every framework citation use the required form? | not applicable: nothing in the body matches (?i)\b(PCI[ -]DSS\|NIST)\b |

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
