---
id: 3001
owner: Platform Team
---
# Adopt Trunk-Based Development

## Revision history

| Version | Date | Changes |
|---------|------|---------|
| 0.2 | 2026-11-24 | Added the rollout plan |
| 0.1 | 2026-11-10 | Initial draft |

## Summary

Teams merge small changes to one shared branch every day instead of keeping long-lived feature branches.

## Motivation

Long-lived branches produce large merges, which conflict with [Code Review](../Standards/Code%20Review.md) and its limit on the size of a change. Merging daily keeps each change small and easy to undo, in line with [Release Process](doc:2002).

## Proposal

1. Every team merges to the main branch at least once a working day.
2. Unfinished work is hidden behind a switch, not kept on a branch.
3. A branch lives for no more than two working days.

## Rollout

One pilot team starts in the first month. The rest follow once the pilot has run for two release cycles without an increase in faults.

## Open questions

- Which teams have release trains that make daily merging hard?
- Does the pilot need a change to the review tooling?
