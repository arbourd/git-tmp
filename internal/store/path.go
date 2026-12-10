package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

const (
	dirName = ".tmp"
	marker  = ".gitignore"
)

var (
	ErrUnsafe  = errors.New("unsafe store")
	errSymlink = errors.New("symlink in store path")
	entryName  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// Path ensures the store and requested directories exist. visible is true if Git
// reports that a newly created store is visible.
func Path(ctx context.Context, worktree string, args []string) (path string, visible bool, err error) {
	var name string
	var directory bool
	if len(args) != 0 {
		name, err = cleanPath(args[0])
		if err != nil {
			return "", false, err
		}
		directory = strings.HasSuffix(args[0], string(filepath.Separator))
	}

	tracked, err := git(ctx, worktree, "ls-files", "-z", "--", dirName)
	if err != nil {
		return "", false, err
	}
	if len(tracked) != 0 {
		return "", false, fmt.Errorf("%w: .tmp contains tracked entries", ErrUnsafe)
	}

	dir, created, err := openStore(worktree)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = dir.Close() }()

	if err := rejectSymlink(dir, pinsFile); err != nil {
		return "", false, err
	}

	if name != "" {
		if err := ensurePath(dir, name, directory); err != nil {
			return "", false, err
		}
	}
	if created {
		visible, err = storeVisible(ctx, worktree)
		if err != nil {
			return "", false, err
		}
	}
	return filepath.Join(worktree, dirName, name), visible, nil
}

func openStore(worktree string) (*os.Root, bool, error) {
	root, err := os.OpenRoot(worktree)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = root.Close() }()

	lock, err := lockWorktree(root)
	if err != nil {
		return nil, false, err
	}
	defer lock.Close()

	err = root.Mkdir(dirName, 0o755)
	created := err == nil
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, false, err
	}
	dir, err := openDirectory(root, dirName)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", ErrUnsafe, err)
	}

	if created {
		err = writeMarker(dir)
	} else {
		err = checkManaged(dir)
	}
	if err != nil {
		return nil, false, errors.Join(err, dir.Close())
	}
	return dir, created, nil
}

func writeMarker(dir *os.Root) error {
	file, err := dir.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.WriteString("*\n")
	return errors.Join(err, file.Close())
}

// checkManaged reports ErrUnsafe unless dir has the marker git-tmp writes.
func checkManaged(dir *os.Root) error {
	if err := checkMarker(dir); err != nil {
		return fmt.Errorf("%w: rename .tmp or adopt it by adding a regular .tmp/.gitignore containing only *: %v", ErrUnsafe, err)
	}
	return nil
}

func checkMarker(dir *os.Root) error {
	info, err := dir.Lstat(marker)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New(".gitignore must be a regular file")
	}
	file, err := dir.OpenFile(marker, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) {
		return errors.New(".gitignore changed while opening it")
	}
	content, err := io.ReadAll(io.LimitReader(file, 4))
	if err != nil {
		return err
	}
	switch string(content) {
	case "*", "*\n", "*\r\n":
		return nil
	default:
		return errors.New(".gitignore must contain a single * pattern")
	}
}

func ensurePath(dir *os.Root, name string, directory bool) error {
	parent, leaf := name, ""
	if !directory {
		parent, leaf = filepath.Split(name)
		parent = strings.TrimSuffix(parent, string(filepath.Separator))
	}

	current := dir
	defer func() {
		if current != dir {
			_ = current.Close()
		}
	}()
	for component := range strings.SplitSeq(parent, string(filepath.Separator)) {
		if component == "" {
			break
		}
		if err := current.Mkdir(component, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		next, err := openDirectory(current, component)
		if err != nil {
			return err
		}
		if current != dir {
			_ = current.Close()
		}
		current = next
	}
	if leaf == "" {
		return nil
	}
	_, err := targetInfo(current, leaf)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if errors.Is(err, errSymlink) {
		return fmt.Errorf("%q is a symlink", name)
	}
	return err
}

func openDirectory(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%q: %w", name, errSymlink)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory: %w", name, syscall.ENOTDIR)
	}

	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := dir.Stat(".")
	if err != nil {
		return nil, errors.Join(err, dir.Close())
	}
	if !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("%q changed while opening it", name), dir.Close())
	}
	return dir, nil
}

func rejectSymlink(dir *os.Root, name string) error {
	info, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: .tmp/%s is a symlink", ErrUnsafe, name)
	}
	return nil
}

func cleanPath(path string) (string, error) {
	name := filepath.Clean(path)
	entry, _, _ := strings.Cut(name, string(filepath.Separator))
	if !filepath.IsLocal(name) || !entryName.MatchString(entry) || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("invalid store path %q", path)
	}
	return name, nil
}

func lockWorktree(root *os.Root) (*os.File, error) {
	file, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	// Lock the directory without creating a lock file.
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return nil, errors.Join(fmt.Errorf("lock worktree store: %w", err), file.Close())
	}
	return file, nil
}

func withParent(dir *os.Root, name string, fn func(*os.Root, string) error) error {
	current := dir
	defer func() {
		if current != dir {
			_ = current.Close()
		}
	}()
	for {
		component, rest, nested := strings.Cut(name, string(filepath.Separator))
		if !nested {
			return fn(current, name)
		}
		next, err := openDirectory(current, component)
		if err != nil {
			return err
		}
		if current != dir {
			_ = current.Close()
		}
		current, name = next, rest
	}
}

func targetInfo(dir *os.Root, name string) (info fs.FileInfo, err error) {
	err = withParent(dir, name, func(parent *os.Root, leaf string) error {
		var err error
		info, err = parent.Lstat(leaf)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%q: %w", name, errSymlink)
		}
		return err
	})
	return info, err
}
