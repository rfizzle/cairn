<!-- Id: 4002 -->
<!-- Owner: Platform Team -->

# Use One Database Per Service

## Revision history

| Version | Updated |
|---------|---------|
| 1.0 | 2026-08-21 |

## Context

Services that share a database can break each other with a schema change, and no single team can say who depends on a table. This works against [Own What You Ship](doc:1001), which makes one team answerable for one service.

## Decision

Each service owns its database. Other services read its data only through its interface. Backups of each database are restored as described in the [Restore a Database Backup](../Runbooks/Restore%20a%20Database%20Backup.md) runbook.

## Consequences

- A team can change its schema without asking others.
- Reports that join data from several services need an explicit data feed.
- The number of databases to back up and restore grows with the number of services.
