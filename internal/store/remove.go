package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Remove processes each requested path and drops pins for successful removals.
func Remove(ctx context.Context, worktree string, paths []string, force bool, warn func(error)) error {
	return withStore(worktree, true, func(dir *os.Root) error {
		var pins, active pinSet
		if dir != nil {
			var err error
			pins, err = readPins(dir)
			if err != nil {
				return err
			}
			active = pins.active(dir)
		}
		removal := findRemover(warn)
		path := filepath.Join(worktree, dirName)
		changed := false
		remove := func(requested string) error {
			name, err := cleanPath(requested)
			switch {
			case err != nil:
				return err
			case dir == nil:
				return fs.ErrNotExist
			case active.protects(name) && !force:
				return errors.New("path is pinned or contains a pin (use --force to remove it)")
			}
			if err := removal.remove(ctx, dir, path, name); err != nil {
				return err
			}
			if pins.drop(name) {
				changed = true
			}
			return nil
		}

		var failures []error
		for _, requested := range paths {
			if err := remove(requested); err != nil {
				failures = append(failures, fmt.Errorf("remove %q: %w", requested, err))
			}
		}
		if changed {
			failures = append(failures, writePins(dir, pins))
		}
		return errors.Join(failures...)
	})
}

type remover struct {
	command string
	args    []string
	warn    func(error)
	warned  bool
}

// findRemover prefers trash, then gio trash, and falls back to permanent deletion.
func findRemover(warn func(error)) remover {
	if path, err := exec.LookPath("trash"); err == nil {
		return remover{command: path, warn: warn}
	}
	if path, err := exec.LookPath("gio"); err == nil {
		return remover{command: path, args: []string{"trash"}, warn: warn}
	}
	return remover{warn: warn}
}

func (r *remover) remove(ctx context.Context, dir *os.Root, path, name string) error {
	return withParent(dir, name, func(parent *os.Root, leaf string) error {
		info, err := parent.Lstat(leaf)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errSymlink
		}
		if r.command == "" {
			if !r.warned {
				r.warn(errors.New("trash and gio are unavailable, deleting permanently"))
				r.warned = true
			}
			return parent.RemoveAll(leaf)
		}

		target := filepath.Join(path, name)
		output, err := exec.CommandContext(ctx, r.command, append(r.args, target)...).CombinedOutput()
		if err == nil {
			return nil
		}
		tool := filepath.Base(r.command)
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return fmt.Errorf("%s: %s: %w", tool, detail, err)
		}
		return fmt.Errorf("%s: %w", tool, err)
	})
}
