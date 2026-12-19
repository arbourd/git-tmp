package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestComplete(t *testing.T) {
	worktree := t.TempDir()
	if got, err := Complete(worktree, ""); err != nil || len(got) != 0 {
		t.Fatalf("missing store: %v, %v", got, err)
	}
	root := filepath.Join(worktree, ".tmp")
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("completion created store: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".gitignore", "notes/plan.md"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		parent := filepath.Join(root, "notes", "a\nb")
		if err := os.Mkdir(parent, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(parent, "plan.md"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if got, err := Complete(worktree, "link/"); err == nil || len(got) != 0 {
		t.Fatalf("completion followed symlink: %v, %v", got, err)
	}
	for _, tc := range []struct {
		prefix string
		want   []string
	}{
		{"", []string{"notes/"}},
		{"notes/pl", []string{"notes/plan.md"}},
		{"../", nil},
		{"notes/a\nb/", nil},
	} {
		got, err := Complete(worktree, tc.prefix)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("Complete(%q) = %v, %v; want %v", tc.prefix, got, err, tc.want)
		}
	}
}
