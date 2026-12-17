package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/arbourd/git-tmp/internal/store"
)

// Version is set via -ldflags at build time.
var Version = "dev"

const usage = `Usage: git-tmp [command] [options] [path...]

Manage the worktree's ignored .tmp/ store for working documents.

Commands:
  ls      List entries in this worktree (default)
  path    Create the store and print the absolute path to a path in it
  pin     Protect a path from rm and prune
  unpin   Remove a path's protection
  rm      Remove paths from the store
  prune   Remove unpinned entries older than the prune age

Arguments:
  path  A path relative to .tmp/, such as auth/plan.md
        A trailing / makes path create a folder

Options:
  --all            List entries in every worktree (ls)
  --json           Print entries as JSON (ls)
  --force          Remove pinned paths and their pins (rm)
  --older <age>    Age such as 2w or 36h (prune; default: tmp.pruneAge or 3d)
  -n               Print what prune would remove without removing it
  -h, --help       Show this help message
  -v, --version    Show version`

func main() {
	os.Exit(run(context.Background(), "", os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, dir string, args []string, stdout, stderr io.Writer) int {
	warn := func(err error) {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", err)
	}
	err := execute(ctx, dir, args, stdout, warn)
	if err == nil {
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "error: %s\n", err)
	switch {
	case errors.Is(err, store.ErrNoWorktree):
		return 128
	case errors.Is(err, store.ErrUnsafe):
		return 2
	default:
		return 1
	}
}

type options struct {
	command string
	paths   []string
	json    bool
	all     bool
	force   bool
	dry     bool
	older   string
}

func processArgs(args []string) (options, error) {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		switch arg {
		case "--help", "-h":
			return options{command: "help"}, nil
		case "--version", "-v":
			return options{command: "version"}, nil
		}
	}

	opts := options{command: "ls"}
	if len(args) > 0 {
		opts.command, args = args[0], args[1:]
	}
	positional := false
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case !positional && arg == "--":
			positional = true
		case positional || !strings.HasPrefix(arg, "-"):
			opts.paths = append(opts.paths, arg)
		case opts.command == "ls" && arg == "--json":
			opts.json = true
		case opts.command == "ls" && arg == "--all":
			opts.all = true
		case opts.command == "rm" && arg == "--force":
			opts.force = true
		case opts.command == "prune" && arg == "-n":
			opts.dry = true
		case opts.command == "prune" && arg == "--older":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
				return options{}, fmt.Errorf("--older requires an age\n\n%s", usage)
			}
			opts.older, args = args[0], args[1:]
		default:
			return options{}, fmt.Errorf("unknown option %q for %q\n\n%s", arg, opts.command, usage)
		}
	}

	var valid bool
	switch count := len(opts.paths); opts.command {
	case "ls", "prune":
		valid = count == 0
	case "path":
		valid = count <= 1
	case "pin", "unpin":
		valid = count == 1
	case "rm":
		valid = count > 0
	default:
		return options{}, fmt.Errorf("unknown command %q\n\n%s", opts.command, usage)
	}
	if !valid {
		return options{}, fmt.Errorf("invalid number of arguments for %q\n\n%s", opts.command, usage)
	}
	return opts, nil
}

func execute(ctx context.Context, dir string, args []string, stdout io.Writer, warn func(error)) error {
	// Internal protocol used by the shell completion scripts.
	if len(args) > 0 && args[0] == "--complete" {
		prefix := ""
		if len(args) > 1 {
			prefix = args[1]
		}
		worktree, err := store.Discover(ctx, dir)
		if err != nil {
			return err
		}
		matches, err := store.Complete(worktree, prefix)
		if err != nil {
			return err
		}
		for _, match := range matches {
			if _, err := fmt.Fprintln(stdout, match); err != nil {
				return err
			}
		}
		return nil
	}
	opts, err := processArgs(args)
	if err != nil {
		return err
	}
	switch opts.command {
	case "help":
		_, err := fmt.Fprintln(stdout, usage)
		return err
	case "version":
		_, err := fmt.Fprintf(stdout, "git-tmp %s\n", Version)
		return err
	}

	worktree, err := store.Discover(ctx, dir)
	if err != nil {
		return err
	}
	switch opts.command {
	case "ls":
		return list(ctx, worktree, opts, stdout, warn)
	case "pin", "unpin":
		return store.Pin(worktree, opts.paths[0], opts.command == "pin")
	case "rm":
		return store.Remove(ctx, worktree, opts.paths, opts.force, warn)
	case "prune":
		return store.Prune(ctx, worktree, opts.older, opts.dry, time.Now, func(path string) error {
			_, err := fmt.Fprintln(stdout, path)
			return err
		}, warn)
	case "path":
		path, visible, err := store.Path(ctx, worktree, opts.paths)
		if err != nil {
			return err
		}
		if visible {
			warn(errors.New(".tmp/ is visible to Git"))
		}
		_, err = fmt.Fprintln(stdout, path)
		return err
	}
	return nil
}

type listedEntry struct {
	store.Entry
	Worktree string  `json:"worktree,omitempty"`
	Branch   *string `json:"branch,omitempty"`
}

func list(ctx context.Context, worktree string, opts options, stdout io.Writer, warn func(error)) error {
	trees := []store.Worktree{{Path: worktree}}
	if opts.all {
		var err error
		trees, err = store.Worktrees(ctx, worktree)
		if err != nil {
			return err
		}
	}

	rows := []listedEntry{}
	for _, tree := range trees {
		entries, err := store.List(tree.Path, warn)
		switch {
		case err == nil:
		case opts.all && errors.Is(err, fs.ErrNotExist):
			continue
		case opts.all && tree.Path != worktree && errors.Is(err, store.ErrUnsafe):
			warn(fmt.Errorf("list %q: %w", tree.Path, err))
			continue
		default:
			return fmt.Errorf("list %q: %w", tree.Path, err)
		}
		for _, entry := range entries {
			row := listedEntry{Entry: entry}
			if opts.all {
				row.Worktree, row.Branch = tree.Path, &tree.Branch
			}
			rows = append(rows, row)
		}
	}
	if opts.json {
		return json.NewEncoder(stdout).Encode(rows)
	}
	return listTable(stdout, rows, opts.all)
}

func listTable(stdout io.Writer, rows []listedEntry, all bool) error {
	if len(rows) == 0 {
		return nil
	}
	table := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	header := "NAME\tMODIFIED\tFILES\tPINNED"
	if all {
		header = "WORKTREE\tBRANCH\t" + header
	}
	if _, err := fmt.Fprintln(table, header); err != nil {
		return err
	}
	for _, entry := range rows {
		var prefix string
		if all {
			prefix = entry.Worktree + "\t" + *entry.Branch + "\t"
		}
		if _, err := fmt.Fprintf(table, "%s%s\t%s\t%d\t%t\n", prefix, entry.Name, entry.Modified.Format(time.RFC3339), entry.Files, entry.Pinned); err != nil {
			return err
		}
	}
	return table.Flush()
}
