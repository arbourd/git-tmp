package store

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"syscall"
)

const (
	pinsFile       = ".pins"
	pinsTempPrefix = ".pins-"
)

type pinSet map[string]struct{}

// Pin adds or removes a path from the current worktree's pin file.
func Pin(worktree, path string, add bool) error {
	name, err := cleanPath(path)
	if err != nil {
		return err
	}
	if strings.ContainsRune(name, '\n') {
		return fmt.Errorf("pin path %q contains a newline", name)
	}

	return withStore(worktree, true, func(dir *os.Root) error {
		if dir == nil {
			if add {
				return missingPinTarget(name)
			}
			return nil
		}
		_, err := targetInfo(dir, name)
		if err != nil && !missingTarget(err) {
			return err
		}
		exists := err == nil
		pins, err := readPins(dir)
		if err != nil {
			return err
		}
		if _, pinned := pins[name]; pinned == add {
			return nil
		}
		switch {
		case !add:
			delete(pins, name)
		case !exists:
			return missingPinTarget(name)
		default:
			pins[name] = struct{}{}
		}
		return writePins(dir, pins)
	})
}

func readPins(dir *os.Root) (pinSet, error) {
	pins := make(pinSet)
	info, err := dir.Lstat(pinsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return pins, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: .tmp/.pins must be a regular file", ErrUnsafe)
	}
	file, err := dir.OpenFile(pinsFile, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) {
		return nil, fmt.Errorf("%w: .tmp/.pins changed while opening it", ErrUnsafe)
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(string(content), "\n") {
		if name, err := cleanPath(line); err == nil {
			pins[name] = struct{}{}
		}
	}
	return pins, nil
}

func writePins(dir *os.Root, pins pinSet) error {
	name := pinsTempPrefix + rand.Text()
	file, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Remove(name) }()

	if len(pins) != 0 {
		_, err = file.WriteString(strings.Join(slices.Sorted(maps.Keys(pins)), "\n") + "\n")
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return dir.Rename(name, pinsFile)
}

func (pins pinSet) active(dir *os.Root) pinSet {
	active := make(pinSet)
	for name := range pins {
		// Keep the protection when permissions prevent checking whether a pin is stale.
		if _, err := targetInfo(dir, name); !missingTarget(err) && !errors.Is(err, errSymlink) {
			active[name] = struct{}{}
		}
	}
	return active
}

func (pins pinSet) protects(path string) bool {
	for name := range pins {
		if within(name, path) {
			return true
		}
	}
	return false
}

func (pins pinSet) drop(path string) bool {
	changed := false
	for name := range pins {
		if within(name, path) {
			delete(pins, name)
			changed = true
		}
	}
	return changed
}

// within reports whether name is path or lies inside it, ignoring case.
func within(name, path string) bool {
	for {
		if strings.EqualFold(name, path) {
			return true
		}
		i := strings.LastIndexByte(name, '/')
		if i < 0 {
			return false
		}
		name = name[:i]
	}
}

func missingPinTarget(name string) error {
	return fmt.Errorf("pin %q: no such file or folder in .tmp/", name)
}

func missingTarget(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
