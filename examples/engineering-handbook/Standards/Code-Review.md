---
version: 1.0
last_updated: 2026-11-02
---
# Code Review

This standard sets how every change is reviewed before it merges. Terms such as reviewer and blocking comment are defined in the [Glossary](../Glossary/Glossary.md).

## Scope

It covers every change to a repository a team owns: code, configuration and the documentation that ships with a service. It does not cover an experiment that is never merged.

## Values

- [Own What You Ship](../Values/Own-What-You-Ship.md): the author stays accountable for a change after it is approved. A review shares knowledge and catches mistakes; it does not move the accountability.

## Requirements

1. A change MUST be approved by one reviewer who is not its author before it merges.
2. A change MUST NOT exceed 400 changed lines, excluding generated files.
3. The description MUST say what the change does and how to undo it.
4. A blocking comment MUST say what must change to lift the block.
5. The author MUST answer every comment before merging.
6. A reviewer SHOULD give a first response within one working day.

A change that fixes a production fault MAY merge before review, if it is reviewed within one working day.

## Exceptions

The owning team may waive requirement 2 for a mechanical change, such as a rename across a repository, for up to six months. The author records the waiver and how the change was produced in the change description.
