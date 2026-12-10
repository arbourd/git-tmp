// Package store manages the .tmp directory in a Git worktree.
package store

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

var ErrNoWorktree = errors.New("not in a Git worktree")

// Discover returns the absolute root of the worktree containing dir.
func Discover(ctx context.Context, dir string) (string, error) {
	out, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if exitCode(err) == 128 {
		return "", fmt.Errorf("%w: %v", ErrNoWorktree, err)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	command := "git " + strings.Join(args, " ")
	if exited, ok := errors.AsType[*exec.ExitError](err); ok && len(exited.Stderr) != 0 {
		return nil, fmt.Errorf("%s: %s: %w", command, strings.TrimSpace(string(exited.Stderr)), err)
	}
	return nil, fmt.Errorf("%s: %w", command, err)
}

func exitCode(err error) int {
	if exited, ok := errors.AsType[*exec.ExitError](err); ok {
		return exited.ExitCode()
	}
	return -1
}

func storeVisible(ctx context.Context, worktree string) (bool, error) {
	_, err := git(ctx, worktree, "check-ignore", "-q", ".tmp/")
	if exitCode(err) == 1 {
		return true, nil
	}
	return false, err
}
