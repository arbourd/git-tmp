# Architecture

`git-tmp` manages a separate `.tmp/` directory for each Git worktree. It uses Git to find the worktree and read configuration. The store keeps temporary files and records which paths to protect from cleanup.

[`main.go`](main.go) handles command arguments, output, and exit codes. [`internal/store`](internal/store) finds worktrees through Git and manages the files in `.tmp/`. The caller can select a worktree through `git -C`.

`git-tmp` runs on macOS and Linux and requires Git 2.7 or later. It uses the Go standard library. GoReleaser packages the binary and agent skill for distribution through `arbourd/tap`.

## Store layout

A worktree is a checked-out copy of a repository. Git tells `git-tmp` where the worktree starts. Each worktree has its own `.tmp/` at that location. This gives a linked worktree a writable store even when Git metadata and the main checkout are read-only.

```text
<worktree>/.tmp/
  .gitignore    single * pattern and ownership marker
  .pins         sorted paths relative to .tmp/, one per line
  <entry>       top-level file or folder
```

The `.gitignore` file tells Git to ignore the store contents. Its single `*` pattern also marks a store that `git-tmp` can change. `path` refuses to open a store if Git tracks any path under `.tmp/`. It creates the store and any requested folders, then returns the path for the caller to use.

## Store access

`git-tmp` locks the worktree directory while it creates the store or changes pins or entries. The lock lets those operations run one at a time without a separate lock file. `pin` and `unpin` write the updated list to a temporary file, then rename it over `.pins`.

`git-tmp` opens files and folders relative to the store to keep access inside `.tmp/`. A symlink is a file that points to another path. Symlinks at the store root or in `.gitignore` or `.pins` cause exit code 2. A symlink in a command target causes exit code 1. Listing and pruning warn and skip top-level symlinks.

`ls --all` asks Git for the list of worktrees and reads each store in place. If the current store is unsafe, the command exits with code 2. If another store is unsafe, the command warns and skips it.

## Cleanup

`prune` removes whole entries. A folder takes its age from the most recently modified file inside it. If it contains no files, `prune` uses the time the folder last changed. The age limit comes from `--older`, then `tmp.pruneAge`, and defaults to three days.

A pin protects an existing path. `prune` skips any entry with a pin on it or inside it. `rm` protects the requested path if it is pinned or contains a pin, unless you pass `--force`. Pin matching ignores letter case.

Removal uses `trash` if available, then `gio trash`. If neither tool is available, `git-tmp` warns and deletes the target permanently. If the trash command fails, `git-tmp` reports the error and continues with the remaining targets.

## Tests

Tests use real Git repositories and worktrees in `t.TempDir()`. They cover discovery, tracked and unmanaged stores, ignore rules, path safety, entry ages, pins, and removal failures. The prune tests supply a clock so they can test the age cutoff at a fixed time.
