# Cairn: Concept

| Version | Status | Last Updated |
|---------|--------|--------------|
| 0.1 | Draft | 2026-12-09 |

This page shows the model in five pictures and then follows one document from first draft to the highest bar. The reasons behind the model are in the [Vision](vision.md).

## 1. One contract, three uses

The contract for a type is written once. The author's agent, the gate and the drift check all read the same file.

```ascii title One contract, three uses
┌────────────────────────── TYPE CONTRACT (one file per type) ─────────────────────────┐
│  metadata schema  ·  required sections  ·  rules  ·  criteria with examples          │
└──────────┬───────────────────────────────┬───────────────────────────────┬───────────┘
           │ guides                        │ grades                        │ links
           ▼                               ▼                               ▼
┌────────────────────┐          ┌────────────────────┐          ┌──────────────────────┐
│ GUIDE              │          │ GATE               │          │ ALIGN                │
│ agent reads the    │─ draft ─▶│ 1 script checks    │─ pass ──▶│ walks down to the    │
│ contract, then     │          │ 2 AI pass or fail  │          │ documents that       │
│ writes             │◀ finding │ for a named bar    │◀ suspect─│ depend on a change   │
│ drafts are free    │  + fix   │ only when asked    │  marks   │ and marks them       │
└────────────────────┘          └────────────────────┘          └──────────────────────┘
```

## 2. Tiers carry authority down

A document may cite its own tier and the tiers above it. A change travels the other way, to the documents that cite it. When two documents disagree, the finding lands on the lower one.

```ascii title Tiers: references point up, changes travel down
┌──────────────────────────────────────────────────────────────────────────────┐
│ FOUNDATIONAL   Values · Charter                                              │
│ tier criteria: timeless; references nothing                                  │
└──────────────────────────────────────┬───────────────────────────────────────┘
              change marks ▼           │           ▲ may cite
┌──────────────────────────────────────┴───────────────────────────────────────┐
│ CANONICAL      Standards · Conventions                                       │
│ tier criteria: reusable everywhere; names no single team or project          │
└──────────────────────────────────────┬───────────────────────────────────────┘
              change marks ▼           │           ▲ may cite
┌──────────────────────────────────────┴───────────────────────────────────────┐
│ APPLIED        Proposals · Runbooks · Records                                │
│ tier criteria: one case, now; a conflict with a higher tier lands here       │
└──────────────────────────────────────────────────────────────────────────────┘
  orthogonal types (for example Glossary, Meeting Notes) sit outside the stack
```

The tier list is configuration. Another repository may declare two tiers, or four.

## 3. A contract inherits

A type's contract holds only what is special to that type. The rest comes from above.

```ascii title What a Standard is graded against
┌──────────────────────────────────────────────────────────────┐
│ UNIVERSAL criteria          every document                   │
│   e.g. states its claim in the first section                 │
├──────────────────────────────────────────────────────────────┤
│ TIER criteria               every Canonical document         │
│   e.g. names no single team or project                       │
├──────────────────────────────────────────────────────────────┤
│ TYPE criteria               Standard only                    │
│   e.g. each rule says how to tell it was followed            │
├──────────────────────────────────────────────────────────────┤
│ RELATIONSHIPS               from the model file, per type    │
│   must-reference: Value         may-reference: Standard      │
└──────────────────────────────────────────────────────────────┘
```

The first three layers come from contract files. Relationships are set in the model file, `cairn.toml`, next to the type's tier. The criteria and relationships shown are examples.

## 4. The blast radius of a change

When a document changes, Cairn follows the references that point at it. Only the documents one step away become **suspect**: they rely on text that moved. Documents further away are not flagged. They become suspect only if a document they rely on is itself edited. Drift travels one step per human decision, so one change to a Value does not flag half the library.

```ascii title A Value section changes
┌───────────────────┐       ┌───────────────────┐       ┌───────────────────┐
│ CHANGED           │       │ SUSPECT           │       │ NOT FLAGGED       │
│ Value             │──────▶│ Standard          │──────▶│ Proposal          │
│ section 3 edited  │       │ cites section 3   │       │ cites the Standard│
│ (Foundational)    │       │ (Canonical)       │       │ until it is edited│
└─────────┬─────────┘       └───────────────────┘       └───────────────────┘
          │
          │                 ┌───────────────────┐
          └────────────────▶│ IN SYNC           │
                            │ Standard          │
                            │ cites section 5   │
                            └───────────────────┘
```

An author clears a suspect mark in one of three ways:

| Action | Meaning |
|---|---|
| **Confirm** | I read the change. My document still agrees. |
| **Edit, then confirm** | My document was wrong after the change. I fixed it. This may make the next step suspect. |
| **Record a deviation** | My document differs on purpose. Here is why. |

Alignment is a separate question from quality. A well-written document can still be out of step with its source.

## 5. Bars and the ratchet

Cairn does not know a document's status. It knows which bars a document has met.

```ascii title A document can rise freely and cannot slip back unnoticed
  bar met
     ▲
     │                          ┌─────────────────────────────▶  substance
     │                          │   a change that fails substance
     │            ┌─────────────┘   is now blocked
     │            │                                              structure
     │            │   a change that fails structure
     │  ──────────┘   is now blocked
     │  new document: nothing blocks                             none
     └──────────────────────────────────────────────────────▶ time
```

A team maps its own process onto the bars, outside Cairn. For example, a team may decide that a document marked final must have met `substance`.

## 6. One document, from first draft to the substance bar

An author asks the agent for a new Standard on code review.

1. **Brief.** The agent asks Cairn for the brief of this document. Cairn works out the type from the model (here, the directory `Standards/`) and returns a short brief: required sections, the criteria, and the rule that a Standard must reference a Value.
2. **Draft.** The author and agent write. The document has met no bar, so nothing blocks. The agent can run the script checks at any time and sees findings with a fix for each.
3. **Ask for the structure bar.** Cairn runs the script checks. One finding: no Value is referenced. The agent proposes the link, and the author accepts. The document passes, and Cairn records that it has met `structure`.
4. **Ask for the substance bar.** A fresh agent that did not write the text answers each criterion. Eleven pass. One fails: "each rule says how to tell it was followed", with the rule that lacks it quoted. The author adds the test, and the document passes.
5. **Pin.** Cairn records which revision of each referenced document this Standard was written against, and that the Standard has met `substance`.
6. **Process.** What happens next is the team's business. For example, the author sends the document for peer review.
7. **Later.** Someone edits the Value this Standard references. Cairn marks the Standard suspect and names the changed section. The owner confirms in the next session, and the mark clears.

At no point did anyone open a dashboard. When someone wants the view of the whole library, `cairn report` prints it on demand: how the documents stand against the targets of their types, which required documents are missing, and which fixes would raise the score most. Nothing is stored to make it.

## Related

- [Vision](vision.md)
- [Architecture](architecture.md)
