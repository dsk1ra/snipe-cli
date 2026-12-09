# Working on snipe

Every change reaches `develop` through a pull request, and `develop` reaches
`main` through a release pull request. Nobody commits to either branch
directly; branch protection refuses the push.

## Branches

| Branch | What it holds | Who writes to it |
|--------|---------------|------------------|
| `main` | released code, one merge per release, tagged `vX.Y.Z` | release PRs only |
| `develop` | everything merged since the last release | topic-branch PRs only |
| `<type>/<topic>` | one change in progress | the person making it |

A topic branch starts from the current `develop` and is named after its commit
type and what it does: `fix/phase1-oom-fallback`, `feat/office-day-cap`,
`perf/eval-threads`, `docs/mcp-server-plan`. The types are the commit types
below. `exp/<topic>` is for an experiment that may never merge; close its PR,
or never open one, and write the result into `docs/` on a `docs/` branch.

One branch carries one change. A fix found while building a feature gets its
own branch, unless the feature cannot work without it.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/): `type(scope):
summary`, the summary in the imperative and lower case.

- Types: `feat`, `fix`, `perf`, `refactor`, `test`, `docs`, `chore`.
- Scope is the package or area: `phase1`, `fit`, `fill`, `scan`, `tui`.
- The body says why, with the numbers that decided it: what was measured,
  on what, and what it was before. Many docs quote commit hashes, so a commit
  is never rewritten once pushed.
- No `Co-Authored-By` or other AI attribution lines.
- Stage files by name. The live home keeps backups, data exports and state
  next to the code, and not all of it is in `.gitignore`.

A change a user would notice gets a `CHANGELOG.md` entry under
`[Unreleased]` in the same PR.

## Pull requests

1. Before opening: `go test ./...` passes, and the gates that cover the change
   have been run (`go run ./cmd/gate <name> <home>`; the header of
   `cmd/gate/main.go` lists them and what each measures).
2. Open the PR into `develop`. The body says what changed, why, and how it was
   checked, with the commands and their results. CI runs `go test ./...` on
   every PR. The gates need the cached JDs and a real cv.md, which are never
   committed, so their results go in the body.
3. The repo owner reviews and merges. Whoever opened the PR does not merge it.
4. Merge with a merge commit, not squash or rebase, so the hashes the docs
   quote stay in `develop`'s history. Merged branches are deleted
   automatically.

**Dependent changes are stacked.** When branch B needs branch A, B starts from
A and its PR targets A. Once A merges and its branch is deleted, GitHub
retargets B's PR to `develop`. Merge a stack bottom first.

**A branch that falls behind** gets `develop` merged into it if it conflicts.
Rebase only a branch nobody else has pulled and no PR is open on.

## Releases

1. Branch `release/X.Y.Z` from `develop`. Move the `[Unreleased]` entries in
   `CHANGELOG.md` under `[X.Y.Z] - date`. The changelog heading and the tag
   are the version; nothing in the code carries it.
2. PR it into `develop`, then open the release PR from `develop` into `main`.
3. After the release PR merges, tag the merge commit `vX.Y.Z` on `main` and
   push the tag.
