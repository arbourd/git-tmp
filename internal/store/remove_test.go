package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveUsesGioWhenTrashUnavailable(t *testing.T) {
	path := t.TempDir()
	bin := t.TempDir()
	gio := filepath.Join(bin, "gio")
	log := filepath.Join(bin, "calls")
	if err := os.WriteFile(gio, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$GIT_TMP_TEST_GIO_LOG\"\nexec /bin/rm -- \"$2\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("GIT_TMP_TEST_GIO_LOG", log)
	target := filepath.Join(path, "notes.md")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	removal := findRemover(func(err error) { t.Error(err) })
	if err := removal.remove(t.Context(), dir, path, "notes.md"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(log); err != nil || string(got) != "trash\n"+target+"\n" {
		t.Fatalf("gio arguments = %q, %v", got, err)
	}
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("target remains: %v", err)
	}
}

func TestRemoveWarnsOnceAndDeletesWhenTrashToolsUnavailable(t *testing.T) {
	path := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	dir, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	var warnings []string
	removal := findRemover(func(err error) { warnings = append(warnings, err.Error()) })

	for _, name := range []string{"first.md", "second.md"} {
		if err := dir.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := removal.remove(t.Context(), dir, path, name); err != nil {
			t.Fatal(err)
		}
		if _, err := dir.Stat(name); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s remains: %v", name, err)
		}
	}
	if len(warnings) != 1 || warnings[0] != "trash and gio are unavailable, deleting permanently" {
		t.Fatalf("warnings = %q", warnings)
	}
}
