# ARCHITECTURE.md

`git-tmp` manages a separate `.tmp/` directory for each Git worktree. The store holds temporary files and records which paths to protect from cleanup. For the full command reference, see [README.md](README.md) and [man/git-tmp.1](man/git-tmp.1).

## Project structure

| Path | Responsibility |
| --- | --- |
| [main.go](main.go) | Parses commands, dispatches store operations, and reports results. |
| [internal/store](internal/store) | Finds worktrees and manages the files, pins, and cleanup in each store. |
| [internal/gittest](internal/gittest) | Creates disposable Git repositories for tests. |

## Command flow

`execute` parses the command and calls `store.Discover` to resolve the worktree root. It passes that root to the selected operation in `internal/store`. Listing across worktrees uses `store.Worktrees` to find each store and read it in place. Shell completion calls `store.Complete` through an internal CLI command to list matching paths without creating the store.

## Store

A worktree is a checked-out copy of a repository. Git tells `git-tmp` where the worktree starts. Each worktree has its own `.tmp/` at that location. This gives a linked worktree a writable store even when Git metadata and the main checkout are read-only.

```text
<worktree>/.tmp/
  .gitignore    single * pattern and ownership marker
  .pins         sorted paths relative to .tmp/, one per line
  <entry>       top-level file or folder
```

The `.gitignore` file tells Git to ignore the store contents. Its single `*` pattern also marks a store that `git-tmp` can change. [`path`](internal/store/path.go) refuses to open a store if Git tracks any path under `.tmp/`. It creates the store and any requested folders, then returns the path for the caller to use.

`git-tmp` locks the worktree directory while it creates the store or changes pins or entries. The lock lets those operations run one at a time without a separate lock file. [`pin` and `unpin`](internal/store/pins.go) write the updated list to a temporary file, then rename it over `.pins`.

Store operations open paths relative to an `os.Root` for `.tmp/`. They reject symbolic links in the store root, metadata files, and command targets. Listing and pruning skip top-level symbolic links.

## Cleanup

[`prune`](internal/store/prune.go) removes whole entries. A folder takes its age from the most recently modified file inside it. If it contains no files, `prune` uses the time the folder last changed. The age limit comes from the command or Git configuration.

A pin protects an existing path. `prune` skips any entry with a pin on it or inside it. `rm` protects the requested path if it is pinned or contains a pin, unless the CLI requests forced removal. Pin matching ignores letter case.

Removal uses `trash` if available, then `gio trash`. If neither tool is available, `git-tmp` warns and deletes the target permanently. If the trash command fails, `git-tmp` reports the error and continues with the remaining targets.

## External integrations

`internal/store` uses Git to locate worktrees, read configuration, and check whether Git tracks or ignores store paths. For removal, it uses `trash` or `gio trash` when available.

## Testing

[main_test.go](main_test.go) and [commands_test.go](commands_test.go) use real Git repositories and worktrees in `t.TempDir()`. They cover discovery, tracked and unmanaged stores, ignore rules, path safety, entry ages, pins, and removal failures. The prune tests supply a clock so they can test the age cutoff at a fixed time.
