---
id: 2003
owner: Platform Team
last_updated: 2026-09-18
---
# Testing

**Version:** 1.0

## Scope

This standard covers the automated tests that accompany a change to a service. It does not cover manual exploratory testing.

## Values

Tests are what make a change safe to undo and safe to ship, so this standard rests on [Small Reversible Changes](../Values/Small%20Reversible%20Changes.md). The author runs the tests and answers for them, as [Own What You Ship](doc:1001) says.

## Requirements

- New behaviour MUST have a test that fails without the change.
- A fixed fault MUST have a test that reproduces it.
- The full suite MUST pass before a change merges, and MUST run in under 10 minutes.
- A test MUST NOT depend on the network or on the order in which tests run.
- A flaky test MUST be fixed or removed within 5 working days of being found.

## Related

- [Code Review](../Standards/Code%20Review.md)
- [Release Process](doc:2002)
