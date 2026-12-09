---
id: 2002
owner: Platform Team
---
# Release Process

## Revision history

| Version | Updated |
|---------|---------|
| 1.0 | 2026-10-30 |

## Scope

This standard covers how a reviewed change reaches production. It applies to every service the engineering group runs.

## Values

A release is one more small change, so it follows [Small Reversible Changes](../Values/Small%20Reversible%20Changes.md). The team that releases owns the result, as [Own What You Ship](doc:1001) says.

## Requirements

- A release MUST contain only changes that were approved under [Code Review](../Standards/Code%20Review.md).
- A release MUST have a tested way back to the previous version, and the team MUST be able to use it within 15 minutes.
- A release MUST go first to a small share of traffic, no more than 5 percent, and stay there for at least 10 minutes.
- The team MUST watch error rate and latency while the release is on the small share.
- A release MUST NOT start in the last two hours of the working day or on a day before a holiday.
- A fix for a production fault MAY skip the small share if an owner agrees in writing.

## Related

- [Testing](../Standards/Testing.md)
- [Glossary](doc:6001)
