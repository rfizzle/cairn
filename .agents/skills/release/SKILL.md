---
name: release
description: Use this skill when cutting, preparing or reviewing a release of Cairn, when asked to "cut a release", "tag vX.Y.Z", "bump the version", "update the changelog" or "write release notes", or when deciding which version number comes next or whether a change is breaking. Covers the annotated tag, the CHANGELOG.md in Keep a Changelog form, and the checks before a tag. The agent prepares the release commit and the local tag and stops; pushing is left to the owner.
license: MIT
metadata:
  author: rfizzle
  standard: agentskills.io
---

# Release

A release is an annotated tag `vMAJOR.MINOR.PATCH` on the default branch
(`master`) and a dated section in `CHANGELOG.md`. Pushing a `v*` tag runs
`.github/workflows/release.yml`, which runs goreleaser (`.goreleaser.yml`):
it waits for the tagged commit's CI run to pass, takes the release notes
from the tag's section of `CHANGELOG.md` (no section, no release), builds the
binaries, signs and notarizes the macOS ones, attaches the
archives with a checksum file and updates the cask in `rfizzle/homebrew-tap`.
Users install with `brew install --cask rfizzle/tap/cairn` or
`go install github.com/rfizzle/cairn/cmd/cairn@vX.Y.Z`; the version comes from
the build information Go records, so there is no version variable to edit.

**The owner pushes.** Never run `git tag`, `git push` or anything that
publishes unless the owner asked for it in this session. When asked to tag,
create the tag locally and stop; give the commands to push and do not run
them.

## Version numbers

Before 1.0 a breaking change bumps MINOR and anything else bumps PATCH.

| Bump | When the release contains |
|---|---|
| MINOR | a new command or flag; a new key in `cairn.toml`, a contract or a pack; a removed or renamed key; a change to a hash input (bump `hash_version`) |
| PATCH | only fixes and internal changes |

A removed or renamed key, and any `hash_version` bump, is a breaking change.
Its changelog line starts with **Breaking:** and says what to do. A
`hash_version` bump says that every attestation will show "contract moved"
until it is attested again.

## CHANGELOG.md

Keep a Changelog: `## [Unreleased]` at the top, then `## [X.Y.Z] - YYYY-MM-DD`
sections, newest first, with compare links at the bottom.

- One line per change, written for a person who uses Cairn.
- Group by Added, Changed, Deprecated, Removed, Fixed, Security.
- No work-item ids, hashes or author names: the docs checker rejects ids
  outside `BACKLOG.md`.
- Leave out tests, CI, build and internal refactors.

## Procedure

1. Check the start: the tree is clean and the branch is `master`.
2. `make ci` and `make cross` pass.
3. Pick the number from the table. If the release holds a breaking change,
   say in plain words what breaks, who is affected and what to do, and
   continue only on the owner's go-ahead.
4. Move the `[Unreleased]` section under `## [X.Y.Z] - YYYY-MM-DD`, leave an
   empty `[Unreleased]`, and add the compare links.
5. Ask the owner to confirm the version and the notes before any tag.
6. Commit `chore(release): vX.Y.Z`. After the owner confirms, create the
   annotated tag locally: `git tag -a vX.Y.Z -m "vX.Y.Z"`.
7. Stop. Summarise the release in a few plain lines and give the commands for
   the owner to run: `git push origin master` and `git push origin vX.Y.Z`.
   Do not run them.

## Definition of done

- The tag is annotated, SemVer, on the head of `master`, and local only.
- `CHANGELOG.md` has a dated section for it with no ids, and every breaking
  entry says what to do.
- `make ci` and `make cross` passed.
- The owner confirmed before the tag, and nothing was pushed.
