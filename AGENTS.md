# AGENTS.md

`git-tmp` manages a separate `.tmp/` store for each worktree.

## Change behavior

- Before changing commands or worktree discovery, read [Command flow](ARCHITECTURE.md#command-flow).
- Before changing file access, pins, or removal, read [Store](ARCHITECTURE.md#store) and [Cleanup](ARCHITECTURE.md#cleanup). Preserve store ownership, symlink checks, and pin protection.
- Use only the Go standard library.

## Test locally

- Use real Git repositories from `internal/gittest` for tests that exercise Git. Use disposable worktrees for manual tests of `prune`, `rm`, and `pin`. Control `PATH` in removal tests to select `trash`, `gio`, or direct deletion.

## Update CLI documentation

- For user-facing CLI changes, update the affected `usage` text in `main.go`, [man page](man/git-tmp.1), [README](README.md), and [bundled skill](skills/git-tmp/SKILL.md). Update the skill when its documented workflows change.
- For new Git commands or flags, verify compatibility with the minimum Git version in [Installation](README.md#installation).

## Validate changes

For GoReleaser changes, run `goreleaser check`. If archive contents change, use a local snapshot to make sure the archive includes the agent skill under `skills/`.

For Go changes, run these checks before reporting completion.

```sh
go vet ./...
go test -race ./...
golangci-lint run
```

Report failures or skipped checks.

## GitHub Release

Use the installed `github-release` skill. Agents must never push tags or publish releases.

Include commits that change the `git-tmp` command, flags, behavior, or output, or the installed files under `completions/`, `man/`, and `skills/`. Skip commits that change only tests, `README.md`, `AGENTS.md`, `ARCHITECTURE.md`, `.agents/`, `.github/`, or Go module and Renovate updates that do not change behavior.
