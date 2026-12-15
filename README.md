# git-tmp

`git tmp` gives each Git worktree a `.tmp/` folder for local plans, reviews, and handoff notes. A worktree is a checked-out copy of a repository. Git ignores the files in `.tmp/`.

## Installation

`git-tmp` runs on macOS and Linux and requires Git 2.36 or later.

Install with Homebrew.

```sh
brew install arbourd/tap/git-tmp
```

## Usage

Run these examples from a Git worktree. A path such as `auth/plan.md` refers to `.tmp/auth/plan.md` in that worktree.

### Write a note

Run `git tmp path` to print the path to `.tmp/`. The command creates `.tmp/` if it does not exist. End a path with `/` to create a folder.

```sh
git tmp path auth/
printf '# Auth plan\n' > "$(git tmp path auth/plan.md)"
```

### Find notes

Run `git tmp` or `git tmp ls` to list entries in the current worktree. Use `--all` to include other worktrees and show their paths and branches.

```sh
git tmp ls --all
```

Add `--json` to get JSON output.

```sh
git tmp ls --all --json
```

### Protect a note

Use `pin` to protect a file or folder from removal. If you pin a file inside a folder, `prune` skips the top-level folder that contains it.

```sh
git tmp pin auth/plan.md
```

Use `unpin` when the note no longer needs protection.

```sh
git tmp unpin auth/plan.md
```

### Clean up old entries

Preview which unpinned entries are older than two weeks.

```sh
git tmp prune -n --older 2w
```

If the preview lists the entries you want to remove, run the same command without `-n`.

```sh
git tmp prune --older 2w
```

If you omit `--older`, `git tmp prune` uses the age in Git configuration or defaults to three days. Set a seven-day default with `git config tmp.pruneAge 7d`. You can also specify weeks (`2w`) or Go durations such as 36 hours (`36h`).

### Remove a specific path

Use `rm` to remove a file or folder by path.

```sh
git tmp rm auth/plan.md
```

If `auth` is pinned or contains a pin, `git tmp rm --force auth` removes the folder and clears its pins.

If `trash` or `gio trash` is available, `git tmp` sends removed files to the trash. If neither command is available, `git tmp` warns you and deletes the files permanently.

Keep documents you need to save outside `.tmp/`. `git worktree remove` and `git clean -fdx` can delete `.tmp/`, including pinned files. Tools that disregard Git ignore rules can still scan `.tmp/`.

If another `git-tmp` command comes first on `PATH`, Git can run that copy.

## Agent skill

Release archives include the [`git-tmp` skill](skills/git-tmp/SKILL.md). Copy `skills/git-tmp/` from the archive into a folder where your agent looks for skills. The skill explains how to use `.tmp/` for working documents and handoff notes.
