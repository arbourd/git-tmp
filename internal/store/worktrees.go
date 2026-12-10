package store

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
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
	separator := "\x00"
	if exitCode(err) == 129 {
		// Git versions before 2.36 support porcelain output without -z.
		out, err = git(ctx, worktree, "worktree", "list", "--porcelain")
		separator = "\n"
	}
	if err != nil {
		return nil, err
	}
	return parseWorktrees(string(out), separator), nil
}

func parseWorktrees(out, separator string) []Worktree {
	var trees []Worktree
	for record := range strings.SplitSeq(out, separator+separator) {
		if tree, ok := parseWorktree(record, separator); ok {
			trees = append(trees, tree)
		}
	}
	slices.SortFunc(trees, func(a, b Worktree) int { return strings.Compare(a.Path, b.Path) })
	return trees
}

// parseWorktree parses one porcelain record, rejecting bare and relative entries.
func parseWorktree(record, separator string) (Worktree, bool) {
	var tree Worktree
	for field := range strings.SplitSeq(record, separator) {
		key, value, _ := strings.Cut(field, " ")
		switch key {
		case "worktree":
			tree.Path = value
			if separator == "\n" && strings.HasPrefix(value, `"`) {
				if path, err := strconv.Unquote(value); err == nil {
					tree.Path = path
				}
			}
		case "branch":
			tree.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "bare":
			return Worktree{}, false
		}
	}
	return tree, filepath.IsAbs(tree.Path)
}
