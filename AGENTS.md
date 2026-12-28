# Repository Instructions (Fork: nguyenlean17/croc)

## Project & Module Rules

- Go module path is `github.com/schollz/croc/v11` (see `go.mod`).
- The CLI uses croc's internal CLI package `github.com/schollz/croc/v11/internal/cli` — **NOT** `urfave/cli`.
- Pure Go only (no CGo, no OS kernel drivers). Reuse existing dependencies from `go.mod` wherever possible.
- See `team/README.md` and `team/prompts/` for the 4-member feature assignments and copy-paste prompts.

## Strict Per-Branch File Ownership (Prevent Merge Conflicts)

Each team member works on a dedicated feature branch and **must only touch their assigned paths**:

- `feat/swarm`: ONLY `src/swarm/`, `src/cli/swarm.go`, and 1 registration line in `src/cli/cli.go`.
- `feat/sync`: ONLY `src/syncengine/`, `src/cli/sync.go`, and 1 registration line in `src/cli/cli.go`.
- `feat/remotefs`: ONLY `src/remotefs/`, `src/cli/remotefs.go`, and 1 registration line in `src/cli/cli.go`.
- `feat/daemon`: ONLY `src/daemon/`, `cmd/crocd/`, `src/cli/daemon.go`, and 1 registration line in `src/cli/cli.go`.

**NEVER** modify `src/croc/croc.go`, `src/tcp/tcp.go`, or another teammate's feature directory.

## Go Checks

After each phase:
1. Run `go test -race` on your feature package(s) (e.g., `go test -race ./src/swarm/...`).
2. Run `go build .` (and `go build ./cmd/crocd` for `feat/daemon`) to verify everything compiles cleanly.

## Version Control with Git

- Ignore any upstream references to `~/dotfiles/git-pr` — that script does not exist in this fork.
- Use standard Git commands (`git add`, `git commit`, `git push origin <your-branch>`) with conventional commit messages (e.g., `feat(swarm): implement piece manifest and scheduler`).
- Open Pull Requests against `nguyenlean17/croc` (`main`), **not** `schollz/croc`.
