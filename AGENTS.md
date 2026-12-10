# AGENTS.md

`git-tmp` is a Go CLI run as `git tmp` that manages a per-worktree `.tmp/` store.

- Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing command behavior, storage, or worktree discovery.
- Update [README.md](README.md), the `usage` text in `main.go`, and [man/git-tmp.1](man/git-tmp.1) when user-facing behavior changes.
- Update the [bundled skill](skills/git-tmp/SKILL.md) when changes affect its commands or workflows.
- Use only the Go standard library.
- Use real Git repositories from `internal/gittest` for tests that exercise Git.

Run all three commands before reporting completion. Report any failures.

```sh
go vet ./...
go test -race ./...
golangci-lint run
```
