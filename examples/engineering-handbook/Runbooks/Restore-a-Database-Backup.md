---
version: 1.0
last_updated: 2026-11-02
---
# Restore a Database Backup

This runbook is how the on-call engineer restores a service database from its latest backup. It follows the standard [Code Review](../Standards/Code-Review.md) for any change it makes to the service, and uses the terms in the [Glossary](../Glossary/Glossary.md).

## When to use it

Use it when data in a service database is lost or corrupted and cannot be repaired by a normal change. Do not use it to undo a single bad write: fix that with a change to the data.

## Steps

1. The on-call engineer tells the owning team that a restore has started, and stops writes to the service.
2. The on-call engineer picks the latest backup taken before the fault, and writes down its time.
3. The on-call engineer restores it into a new, empty database, never over the live one.
4. The owning team checks the restored data against the checks in the Verify section.
5. The on-call engineer points the service at the restored database and resumes writes.
6. The owning team records what was lost between the backup and the fault.

## Verify

- The service starts and answers its health check.
- The row counts of the main tables match the counts noted at the time of the backup, within the writes lost.
- A sample of five recent records, chosen by the owning team, reads back as expected.
