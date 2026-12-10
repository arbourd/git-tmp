package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Entry describes a top-level store item.
type Entry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Dir      bool      `json:"dir"`
	Modified time.Time `json:"modified"`
	Files    int       `json:"files"`
	Pinned   bool      `json:"pinned"`
}

// List reads entries in the current worktree in name order.
func List(worktree string, warn func(error)) ([]Entry, error) {
	entries := []Entry{}
	err := withStore(worktree, false, func(dir *os.Root) error {
		if dir == nil {
			return nil
		}
		pins, err := readPins(dir)
		if err != nil {
			return err
		}
		entries, err = scan(dir, filepath.Join(worktree, dirName), warn)
		if err != nil {
			return err
		}
		active := pins.active(dir)
		for i := range entries {
			entries[i].Pinned = active.protects(entries[i].Name)
		}
		return nil
	})
	return entries, err
}

func scan(dir *os.Root, path string, warn func(error)) ([]Entry, error) {
	children, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(children))
	for _, child := range children {
		name := child.Name()
		if name == marker || name == pinsFile || strings.HasPrefix(name, pinsTempPrefix) {
			continue
		}
		entry, err := scanEntry(dir, path, name)
		if err != nil {
			warn(fmt.Errorf("skip %q: %w", filepath.Join(path, name), err))
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func scanEntry(dir *os.Root, path, name string) (Entry, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return Entry{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return Entry{}, errors.New("symlinks are not supported; remove it by hand")
	}
	entry := Entry{
		Name: name, Path: filepath.Join(path, name), Dir: info.IsDir(),
		Modified: info.ModTime().UTC(), Files: 1,
	}
	if !entry.Dir {
		return entry, nil
	}

	folder, err := openDirectory(dir, name)
	if err != nil {
		return Entry{}, err
	}
	defer func() { _ = folder.Close() }()

	entry.Files = 0
	err = fs.WalkDir(folder.FS(), ".", func(_ string, item fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if item.IsDir() {
			return nil
		}
		info, err := item.Info()
		if err != nil {
			return err
		}
		if entry.Files == 0 || info.ModTime().After(entry.Modified) {
			entry.Modified = info.ModTime().UTC()
		}
		entry.Files++
		return nil
	})
	return entry, err
}

func withStore(worktree string, write bool, fn func(*os.Root) error) error {
	root, err := os.OpenRoot(worktree)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if write {
		lock, err := lockWorktree(root)
		if err != nil {
			return err
		}
		defer lock.Close()
	}

	dir, err := openDirectory(root, dirName)
	if errors.Is(err, fs.ErrNotExist) {
		return fn(nil)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafe, err)
	}
	defer func() { _ = dir.Close() }()

	if write {
		if err := checkManaged(dir); err != nil {
			return err
		}
	}
	for _, name := range []string{marker, pinsFile} {
		if err := rejectSymlink(dir, name); err != nil {
			return err
		}
	}
	return fn(dir)
}
