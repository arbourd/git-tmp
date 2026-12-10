package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const defaultPruneAge = 3 * 24 * time.Hour

// Prune plans or removes old, unpinned entries in the current worktree.
func Prune(ctx context.Context, worktree, older string, dry bool, now func() time.Time, plan func(string) error, warn func(error)) error {
	age, err := pruneAge(ctx, worktree, older)
	if err != nil {
		return err
	}
	cutoff := now().Add(-age)
	path := filepath.Join(worktree, dirName)

	return withStore(worktree, true, func(dir *os.Root) error {
		if dir == nil {
			return nil
		}
		pins, err := readPins(dir)
		if err != nil {
			return err
		}
		entries, err := scan(dir, path, warn)
		if err != nil {
			return err
		}
		active := pins.active(dir)
		stale := slices.DeleteFunc(entries, func(entry Entry) bool {
			return !entry.Modified.Before(cutoff) || active.protects(entry.Name)
		})

		if dry {
			for _, entry := range stale {
				if err := plan(entry.Path); err != nil {
					return err
				}
			}
			return nil
		}

		removal := findRemover(warn)
		var failures []error
		changed := false
		for _, entry := range stale {
			if err := removal.remove(ctx, dir, path, entry.Name); err != nil {
				failures = append(failures, fmt.Errorf("prune %q: %w", entry.Name, err))
				continue
			}
			if pins.drop(entry.Name) {
				changed = true
			}
		}
		if changed {
			failures = append(failures, writePins(dir, pins))
		}
		return errors.Join(failures...)
	})
}

// pruneAge returns older if set, then tmp.pruneAge from Git config, then the default.
func pruneAge(ctx context.Context, worktree, older string) (time.Duration, error) {
	if older != "" {
		return parseAge(older)
	}
	out, err := git(ctx, worktree, "config", "--get", "tmp.pruneAge")
	if exitCode(err) == 1 {
		return defaultPruneAge, nil
	}
	if err != nil {
		return 0, err
	}
	return parseAge(strings.TrimSuffix(string(out), "\n"))
}

func parseAge(text string) (time.Duration, error) {
	var unit time.Duration
	switch {
	case strings.HasSuffix(text, "d"):
		unit = 24 * time.Hour
	case strings.HasSuffix(text, "w"):
		unit = 7 * 24 * time.Hour
	default:
		if age, err := time.ParseDuration(text); err == nil && age >= 0 {
			return age, nil
		}
		return 0, fmt.Errorf("invalid prune age %q", text)
	}

	count, err := strconv.ParseUint(text[:len(text)-1], 10, 64)
	if err != nil || count > uint64(math.MaxInt64/int64(unit)) {
		return 0, fmt.Errorf("invalid prune age %q", text)
	}
	return time.Duration(count) * unit, nil
}
