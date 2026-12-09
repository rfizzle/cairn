---
id: 5001
owner: Platform Team
---
# Restore a Database Backup

## Revision history

| Version | Date | Changes |
|---------|------|---------|
| 1.1 | 2026-11-12 | Added the check after restore |
| 1.0 | 2026-09-02 | Initial version |

## When to use this

Use this runbook when a service has lost data or its database is damaged and the owning team has decided to restore from backup. Restoring is a release under the [Release Process](doc:2002), so it needs a way back and an owner's approval. Terms follow the [Glossary](doc:6001).

## Before you start

- Confirm which backup is wanted and its time.
- Stop writes to the damaged database.
- Tell the owning team and the owner of the repository.

## Steps

1. Restore the chosen backup into a new, empty database next to the damaged one.
2. Check that the row counts of the main tables match the backup report.
3. Point the service at the restored database in a small share of traffic first.
4. Watch error rate and latency for 10 minutes.
5. Move all traffic to the restored database.
6. Keep the damaged database for 7 days, then remove it.

## After the restore

Write down what was lost between the backup time and the fault, and share it with the team that owns the service. Review how the loss happened under [Code Review](../Standards/Code%20Review.md) if a change caused it.
