---
id: 2001
owner: Platform Team
---
# Code Review

## Revision history

| Version | Updated |
|---------|---------|
| 1.2 | 2026-11-20 |

## Scope

This standard covers every change to a repository the engineering group owns: code, configuration, infrastructure definitions and the documentation that ships with a service. It does not cover experiments that are never merged.

Terms such as reviewer, approval and blocking comment have the meaning given in the [Glossary](doc:6001). Testing expectations for a change are set in [Testing](../Standards/Testing.md), and the way a reviewed change reaches production is set in [Release Process](doc:2002).

## Values

Review exists to keep changes small and reversible. These two values explain why the requirements below are written as they are.

- [Small Reversible Changes](../Values/Small%20Reversible%20Changes.md): a reviewer must be able to read a change in one sitting and undo it in one step.
- [Own What You Ship](doc:1001): the author stays accountable for a change after it is approved. A review shares knowledge and catches mistakes; it does not move the accountability.

## Roles

| Role | Duty |
|------|------|
| Author | Keeps the change small, writes the description, answers every comment |
| Reviewer | Reads the whole change, states what was checked, approves or blocks |
| Owner | The team named for the repository; supplies a reviewer when asked |

## How a review runs

1. The author opens the change with a description of what it does and how to undo it.
2. The author asks one reviewer by name. If no one is named, the owner picks one.
3. The reviewer reads the change and the tests, and checks it against the requirements below.
4. The reviewer approves, or blocks with a comment that says what must change.
5. The author answers every comment and merges after approval.

A reviewer who needs more than one sitting to read the change asks the author to split it, rather than reviewing part of it. For the meaning of "blocking comment" see the [Glossary](doc:6001).

## What a reviewer checks

A reviewer reads for the following, in this order, and says which were checked.

- The change does what its description says, and the description says how to undo it.
- The change is small enough to read in one sitting, as the value [Small Reversible Changes](../Values/Small%20Reversible%20Changes.md) asks.
- The tests cover the new behaviour, as set out in [Testing](../Standards/Testing.md).
- Names and comments use the terms defined in the [Glossary](doc:6001).
- Nothing in the change depends on a person remembering to do a step by hand.
- The author can operate what they are shipping, in line with [Own What You Ship](doc:1001).
- Release configuration is unchanged, or an owner has seen it.

## Review Turnaround

A change waits for review at a cost to the author, who cannot move on. Reviewers therefore treat a request as the first task of the morning or after lunch, and answer it before starting new work. If the change is large, or the reviewer cannot read it that day, the reviewer says so in the first hour and either names a colleague who can or asks the author to split the change. An author who has had no reply by the end of the working day asks the owner for a different reviewer. A waiting review is a queue, and the people who feed it and drain it manage it together.

### Out of hours

A change opened late in the day is reviewed on the next working day. A reviewer is never expected to answer outside working hours, and an author never merges a change without approval only because the clock has run out.

### Response times

The times below are measured in working hours from the moment the author asks for review.

| Size of change | First response | Decision |
|----------------|----------------|----------|
| Up to 50 changed lines | 2 hours | 4 hours |
| 51 to 200 changed lines | 4 hours | 1 working day |
| 201 to 400 changed lines | 1 working day | 2 working days |
| Over 400 changed lines | Ask the author to split | Not applicable |
| Production fault fix | 30 minutes | 2 hours |
| Documentation only | 1 working day | 2 working days |
| Configuration only | 4 hours | 1 working day |
| Dependency update | 1 working day | 2 working days |

### Escalation

An author escalates in this order and stops at the first step that produces a reviewer.

1. Ask the named reviewer for a time they can read the change.
2. Ask the owner of the repository for a different reviewer.
3. Ask the owner of a neighbouring repository for a reviewer.
4. Raise the delay in the weekly engineering meeting.
5. Split the change so that part of it can merge while the rest waits.

### Records

The author records in the description who reviewed the change and when. No other record is kept, because the repository history already holds the comments and the approval.

A reviewer who asks for a change to the description edits nothing in it directly.

## Requirements

The requirements in this section use MUST and SHOULD as defined in the [Glossary](doc:6001).

| Id | Requirement | Parameter |
|----|-------------|-----------|
| R1 | A change MUST be approved by one reviewer who is not its author before it merges | One approval |
| R2 | A change MUST NOT exceed the size at which one reviewer can read it in one sitting | 400 changed lines, excluding generated files |
| R3 | The description MUST say what the change does and how to undo it | Two parts, both present |
| R4 | A blocking comment MUST say what must change for the block to be lifted | One condition per block |
| R5 | A reviewer MUST state what was checked when approving | One sentence |
| R6 | The author MUST answer every comment before merging | All comments |
| R7 | A change that touches a release configuration MUST also be approved by an owner | One owner approval |
| R8 | A change that fixes a production fault MAY merge with approval given after the merge | Review within one working day |

Reviewers apply the following guidance when a requirement does not settle a case.

Teams should consider reviewing changes promptly.

A reviewer who is unsure whether a change is too large asks the author to split it. The value [Small Reversible Changes](../Values/Small%20Reversible%20Changes.md) decides any remaining doubt.

## Exceptions

An owner may waive R2 for a mechanical change, such as a rename across a repository, if the author describes how the change was produced and how it was verified. The waiver is recorded in the change description. No other requirement is waived: see [Release Process](doc:2002) for the one case in which review follows the merge, and [Testing](../Standards/Testing.md) for how a reviewer treats missing tests.
