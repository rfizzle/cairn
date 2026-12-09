---
id: 1002
owner: Engineering Leadership
version: 1.4
last_updated: 2026-12-02
---
# Small Reversible Changes

## Statement

We ship in changes small enough to understand in one sitting and simple enough to undo in one step.

## What This Means

A small change has one purpose and can be read, reviewed and tested by one person without help. A reversible change can be undone by reverting it, or by switching it off, without a second change to repair the first.

- Prefer several changes in sequence to one large change.
- Separate a change of behaviour from a change of structure.
- Put a risky change behind a switch that can be turned off without a release.
- Describe in every change how it is undone.

## Why

Large changes hide mistakes, because a reader tires before the end. Irreversible changes turn every mistake into an incident, because the only way out is forward. Small reversible changes keep the cost of being wrong low, which makes it safe to move quickly.

## Exceptions

Some changes cannot be split or undone, such as a migration that rewrites stored data. For these the author states in advance why the change is indivisible, what was done to reduce the risk, and what the recovery plan is if it fails. The exception is decided before the work starts, not after.
