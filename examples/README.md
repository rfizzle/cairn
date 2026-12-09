# Examples

Each directory here is a complete, small setup for Cairn: a `.cairn/` configuration and a few sample documents. Copy one to start your own library, or read one to see how a full configuration looks.

An example is a starting point to change, not a standard to follow. Replace its types, sections and criteria with your own. A test (`internal/cli/examples_test.go`) loads every example, so each one is clean: it validates with no error or warning, its sample documents pass the lowest bar with no finding, and its library shape holds.

| Example | For | Shows |
|---------|-----|-------|
| [security-architecture](security-architecture/README.md) | A security architecture team's handbook | A charter that links its roles, principles, a pattern and a playbook; three tiers; a library that must hold one charter |
| [engineering-handbook](engineering-handbook/README.md) | An engineering team's handbook | Values, standards, decisions and runbooks over three tiers; an orthogonal glossary; full contracts for standards and decisions |

The engineering handbook under `testdata/handbook/` is a test fixture with deliberate faults. It is not an example to copy.

## Adopt an example

1. Copy the configuration into your repository: `cp -r examples/security-architecture/.cairn my-handbook/.cairn`.
2. Run `cairn validate my-handbook`. It must report no error.
3. Delete the sample documents or replace them with your own, and edit `.cairn/cairn.toml` to match your directories.
4. Run `cairn types` to see which type each document got, then `cairn check` on a document and `cairn check --library` for the whole library.

The keys of every file are in the reference pages: [the model](../docs/reference/cairn-toml.md), [contracts](../docs/reference/contract.md) (including how to write a criterion and its anchors) and [packs](../docs/reference/pack.md).
