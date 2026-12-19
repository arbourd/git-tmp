# git-tmp

`git tmp` gives each Git worktree a `.tmp/` folder for local plans, reviews, and handoff notes. A worktree is a checked-out copy of a repository. Git ignores the files in `.tmp/`.

## Installation

Requires Git 2.36 or newer.

Install with Homebrew.

```sh
brew install arbourd/tap/git-tmp
```

Or install with Go.

```sh
go install github.com/arbourd/git-tmp@latest
```

### Shell completions

The [release archives](https://github.com/arbourd/git-tmp/releases) include completion scripts in `completions/`. Keep the scripts in a permanent directory and use absolute paths in shell startup files.

- Bash (4+): Source `completions/git-tmp.bash` from `~/.bashrc`. Load Git's Bash completion first if you use `git tmp`.
- Zsh: Source `completions/git-tmp.zsh` from `~/.zshrc` after `compinit`.
- Fish: Copy `completions/git-tmp.fish` to `$XDG_CONFIG_HOME/fish/completions/` (default: `~/.config/fish/completions/`).

Path completion uses the worktree’s `.tmp/` store. In Fish, change directories before using `git tmp` because its Git completer drops `-C <dir>`.

## Usage

Run these examples from a Git worktree. A path such as `auth/plan.md` refers to `.tmp/auth/plan.md` in that worktree.

### Write a note

Run `git tmp path` to get a file path under `.tmp/`. The command creates missing parent directories.

```sh
printf '# Auth plan\n' > "$(git tmp path auth/plan.md)"
```

### Find notes

Run `git tmp` or `git tmp ls` to list entries in the current worktree. Use `--all` to include other worktrees and show their paths and branches.

```sh
git tmp ls --all
```

### Protect a note

Use `pin` to protect a file or folder from removal. If you pin a file inside a folder, `prune` skips the top-level folder that contains it.

```sh
git tmp pin auth/plan.md
```

Run `git tmp unpin auth/plan.md` to remove the protection.

### Clean up old entries

Preview which unpinned entries are older than two weeks.

```sh
git tmp prune -n --older 2w
```

If the preview lists the entries you want to remove, run the same command without `-n`.

```sh
git tmp prune --older 2w
```

Without `--older`, pruning uses `tmp.pruneAge` from Git configuration or defaults to three days.

`git tmp rm` removes a specific path. Removal uses `trash` or `gio trash` when available.
If neither command is available, `git tmp` warns you and deletes the files permanently.

Keep documents you need to save outside `.tmp/`. `git worktree remove` and `git clean -fdx` can delete `.tmp/`, including pinned files. Tools that disregard Git ignore rules can still scan `.tmp/`.

## Documentation

Run `git tmp -h` for usage. If you installed the man page, run `git tmp --help` to read it.
See [ARCHITECTURE.md](ARCHITECTURE.md) for an overview of the code.

## Agent skill

See the [`git-tmp` agent skill](skills/git-tmp/SKILL.md).

## License

[MIT License](LICENSE)
