---
version: 1.0
last_updated: 2026-11-02
---
# Security Architecture Charter

## Purpose

The security architecture team exists so that every design that reaches production has its trust boundaries written down and reviewed by someone who did not draw them. This charter says what the team does, what it does not do, who does it, and which principles guide it.

## What we do

- Review designs for new systems and for large changes to existing ones, before the build starts.
- Write and keep the reusable patterns that delivery teams build from.
- Advise delivery teams on how to meet a principle in their own design.
- Keep the handbook this charter belongs to.

## What we do not do

- We do not run vulnerability scans or triage alerts. Those requests go to the security operations team.
- We do not approve a team's schedule or budget. We say what a design needs; the delivery team and its manager decide when it is built.
- We do not write production code for other teams. We review it against the design, on request.

## Roles

- [Security Architect](../Roles/Security-Architect.md) owns the handbook and decides whether a design may go to production.
- [Design Reviewer](../Roles/Design-Reviewer.md) reads a design and writes findings against the principles.

When a delivery team rejects a finding, the Security Architect decides within five working days and records the reason beside the finding.

## Principles

- [Least Privilege](../Principles/Least-Privilege.md): a component holds only the access its own work needs.
