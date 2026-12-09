---
id: 4001
owner: Platform Team
---
# Pin Dependencies By Digest

## Revision history

| Version | Date | Changes |
|---------|------|---------|
| 1.0 | 2026-10-05 | Recorded the decision |

## Context

A tag or a version range can point at different content on different days. A build that was safe on Monday may fetch something else on Friday, and the [Release Process](doc:2002) cannot promise a way back to a known version if the inputs move.

## Decision

Every external dependency and base image is referenced by its content digest. A tool proposes updates, which go through [Code Review](../Standards/Code%20Review.md) like any other change.

## Consequences

- Builds are repeatable, and a release can be rebuilt exactly.
- Updates are deliberate: each one is a small change that can be reverted, as [Small Reversible Changes](../Values/Small%20Reversible%20Changes.md) asks.
- The team must review update proposals regularly, or dependencies fall behind.
