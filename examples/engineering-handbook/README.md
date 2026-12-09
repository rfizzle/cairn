# Example: engineering handbook

A setup for an engineering team's handbook: the values the team holds, the standards that follow from them, the decisions the team has recorded, the runbooks it uses and a glossary. It uses no pack: documents carry plain front matter, and links are ordinary relative Markdown links.

This is a starting point. The contracts are a first draft awaiting review by a practitioner; replace the criteria with your team's own before relying on them.

## Types and tiers

| Type | Tier | Directory | Sample | Target bar |
|------|------|-----------|--------|------------|
| `value` | foundational | `Values/` | [Own What You Ship](Values/Own-What-You-Ship.md) | `structure` |
| `standard` | canonical | `Standards/` | [Code Review](Standards/Code-Review.md) | `substance` |
| `decision` | applied | `Decisions/` | [Use One Database Per Service](Decisions/Use-One-Database-Per-Service.md) | `substance` |
| `runbook` | applied | `Runbooks/` | [Restore a Database Backup](Runbooks/Restore-a-Database-Backup.md) | `structure` |
| `glossary` | orthogonal | `Glossary/` | [Glossary](Glossary/Glossary.md) | `structure` |

A link may go to the same tier or an earlier one, so the tiers follow who may cite whom:

- Values hold what the team believes, and cite nothing.
- Standards are followed by every team. Each links the values its rules follow.
- Decisions and runbooks are applied: they describe a choice or a procedure now, and cite standards and values, never the other way.
- The glossary is orthogonal. Any document may link it, and it may link any document.

## What the setup enforces

- The library holds at least one value and at least one runbook, and at most one glossary (`cairn check --library`).
- A standard links at least one value; a decision links a standard or a value; a runbook links a standard.
- Standards and decisions have full contracts, with mechanical rules and at most four criteria each. A criterion that needs a person or a model to read the text, such as whether a decision names a rejected option, is graded at the `substance` bar. The other types have lighter contracts.

## What to change first

1. In `.cairn/cairn.toml`, set the directories your documents live in, and the corpus exclusions.
2. Rewrite the criteria in `.cairn/contracts/standard.toml` and `.cairn/contracts/decision.toml` to the questions your team would ask of its own documents.
3. Replace the sample documents with yours, keeping at least one value and one runbook.
4. Add a type when you need one, with a directory, a tier and a contract.
5. Run `cairn validate`, then `cairn check --library`.
