---
version: 1.0
last_updated: 2026-11-02
---
# Design Reviewer

The Design Reviewer reads designs on behalf of the team named in the [Security Architecture Charter](../Charter/Security-Architecture-Charter.md) and writes findings the delivery team can act on.

## Accountable for

- Each design sent for review gets a written answer within the time the playbook sets.
- Each finding names the principle it rests on and what would resolve it.
- A finding the delivery team disputes is passed to the Security Architect with both views stated.

## Decides

- Which findings a design must resolve before review can close, and which are advice only.
- Whether the design document holds enough detail to be reviewed, and when to send it back.

The Design Reviewer recommends, but does not decide, whether a design may go to production, whether an exception is granted, or how the delivery team resolves a finding. The [Security Architect](Security-Architect.md) decides the first two; the delivery team chooses the third.
