package store

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Complete lists matching store paths without creating the store.
func Complete(worktree, prefix string) ([]string, error) {
	if strings.ContainsAny(prefix, "\r\n\t") {
		return nil, nil
	}
	prefix = filepath.FromSlash(prefix)
	var matches []string
	parent, _ := filepath.Split(prefix)
	if parent != "" {
		path := strings.TrimSuffix(parent, string(filepath.Separator))
		name, err := cleanPath(path)
		if err != nil || name != path {
			return nil, nil
		}
	}
	err := withStore(worktree, false, func(dir *os.Root) error {
		if dir == nil {
			return nil
		}
		return withParent(dir, prefix, func(folder *os.Root, leaf string) error {
			children, err := fs.ReadDir(folder.FS(), ".")
			if err != nil {
				return err
			}
			for _, child := range children {
				name := child.Name()
				if !strings.HasPrefix(name, leaf) || strings.ContainsAny(name, "\r\n\t") || child.Type()&os.ModeSymlink != 0 {
					continue
				}
				if parent == "" && !entryName.MatchString(name) {
					continue
				}
				candidate := filepath.ToSlash(parent + name)
				if child.IsDir() {
					candidate += "/"
				}
				matches = append(matches, candidate)
			}
			return nil
		})
	})
	return matches, err
}
