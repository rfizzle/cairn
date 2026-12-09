---
version: 1.0
last_updated: 2026-11-02
---
# Run a Design Review

This playbook is how the team runs a design review, from the request to the recorded decision. It follows [Least Privilege](../Principles/Least-Privilege.md) and the other principles in the [Security Architecture Charter](../Charter/Security-Architecture-Charter.md).

## When to run it

Run a review when a delivery team sends a design for a new system, or for a change that adds a trust boundary or a new kind of data. Do not run one for a change that only fixes a defect inside an existing boundary.

## Steps

1. The delivery team sends the design document and names a contact.
2. The [Design Reviewer](../Roles/Design-Reviewer.md) checks that the design lists its roles and data flows, or sends it back.
3. The Design Reviewer writes each finding with the principle it rests on and what would resolve it.
4. The delivery team answers each finding: fixed, disputed, or accepted as advice.
5. The Design Reviewer passes each disputed finding to the [Security Architect](../Roles/Security-Architect.md) with both views stated.
6. The Security Architect decides whether the design may go to production, and records the decision.

## Outputs

- The list of findings, each with its answer.
- The recorded decision, kept in the design review log.

When a design uses a pattern from the handbook, such as [Service Authentication](../Patterns/Service-Authentication.md), the reviewer checks the design against that pattern first.
