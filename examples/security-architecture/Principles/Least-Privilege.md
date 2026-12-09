---
version: 1.0
last_updated: 2026-11-02
---
# Least Privilege

## Statement

A component holds only the access its own work needs, for only as long as it needs it.

## What this means for a design

- A service MUST NOT hold a credential that grants more access than its own operations need.
- A design MUST list every role and permission each component holds, so a reviewer can read them in one place.
- Access for a task that runs once MUST end when the task ends.
- A shared account MUST NOT be used where a component can have its own.

## Why

When a component is compromised, the attacker gets what the component could do. A component that holds only what it needs limits the damage to that work. Wide access chosen for convenience turns a small fault into a large one.

Following the principle costs effort: more roles to maintain, and a slower first setup for a new service. The team accepts that cost because the alternative is found only after an incident.

## Exceptions

The [Security Architect](../Roles/Security-Architect.md) may grant an exception for up to six months. The exception is recorded in the design review log, with the reason and the date it ends.
