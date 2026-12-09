# Example: security architecture handbook

A setup for a security architecture team whose handbook starts from a charter. It holds one charter, the roles the charter names, the principles the team follows, a reusable pattern and a playbook. It uses no pack: documents carry plain front matter, and links are ordinary relative Markdown links.

This is a starting point. The contracts are a first draft awaiting review by a practitioner; replace the criteria with your team's own before relying on them.

## Types and tiers

| Type | Tier | Directory | Sample | Target bar |
|------|------|-----------|--------|------------|
| `charter` | foundational | `Charter/` | [Security Architecture Charter](Charter/Security-Architecture-Charter.md) | `substance` |
| `role` | foundational | `Roles/` | [Security Architect](Roles/Security-Architect.md), [Design Reviewer](Roles/Design-Reviewer.md) | `substance` |
| `principle` | foundational | `Principles/` | [Least Privilege](Principles/Least-Privilege.md) | `substance` |
| `pattern` | canonical | `Patterns/` | [Service Authentication](Patterns/Service-Authentication.md) | `substance` |
| `playbook` | applied | `Playbooks/` | [Run a Design Review](Playbooks/Run-a-Design-Review.md) | `substance` |

A link may go to the same tier or an earlier one, so the tiers follow who may cite whom:

- The charter and the roles share the top tier. The charter links each role and each role links back to the charter, which only works when neither is in a later tier.
- Principles sit in the top tier too: they hold whatever the team's design advice rests on, and name no system.
- Patterns sit in the middle. A pattern serves a principle, and a playbook may cite it.
- Playbooks are applied: they describe how work is done now, and cite principles and patterns, never the other way.

## What the setup enforces

- The library holds exactly one charter, at least one role and at least one principle (`cairn check --library`).
- The charter links at least one role and one principle; each role links the charter.
- The charter and principle have full contracts, with mechanical rules and at most four criteria each. A criterion that needs a person or a model to read the text, such as whether the charter says what the team declines, is graded at the `substance` bar. The other types have lighter contracts.

## What to change first

1. In `.cairn/cairn.toml`, set the directories your documents live in, and the corpus exclusions.
2. Rewrite the charter criteria in `.cairn/contracts/charter.toml` to the questions your team would ask of its own charter.
3. Replace the sample documents with yours, keeping one charter.
4. Add a type when you need one, with a directory, a tier and a contract.
5. Run `cairn validate`, then `cairn check --library`.
