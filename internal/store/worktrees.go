package store

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
)

// Worktree identifies a checkout and its branch, if attached.
type Worktree struct {
	Path   string
	Branch string
}

// Worktrees returns the repository's non-bare checkouts sorted by path.
func Worktrees(ctx context.Context, worktree string) ([]Worktree, error) {
	out, err := git(ctx, worktree, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(string(out)), nil
}

func parseWorktrees(out string) []Worktree {
	var trees []Worktree
	for record := range strings.SplitSeq(out, "\x00\x00") {
		if tree, ok := parseWorktree(record); ok {
			trees = append(trees, tree)
		}
	}
	slices.SortFunc(trees, func(a, b Worktree) int { return strings.Compare(a.Path, b.Path) })
	return trees
}

// parseWorktree parses one porcelain record, rejecting bare and relative entries.
func parseWorktree(record string) (Worktree, bool) {
	var tree Worktree
	for field := range strings.SplitSeq(record, "\x00") {
		key, value, _ := strings.Cut(field, " ")
		switch key {
		case "worktree":
			tree.Path = value
		case "branch":
			tree.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "bare":
			return Worktree{}, false
		}
	}
	return tree, filepath.IsAbs(tree.Path)
}
