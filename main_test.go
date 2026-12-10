package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/arbourd/git-tmp/internal/gittest"
)

func TestUsage(t *testing.T) {
	for _, args := range [][]string{{"bogus"}, {"path", "--bogus"}, {"path", "a", "b"}} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), t.TempDir(), args, &stdout, &stderr); code != 1 ||
			stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage:") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, &stdout, &stderr)
		}
	}
}

func TestOutsideWorktree(t *testing.T) {
	repo := gittest.New(t)
	bare := t.TempDir()
	repo.Git(t, "init", "--bare", bare)
	for _, dir := range []string{t.TempDir(), bare} {
		stdout, stderr := invoke(t, dir, 128, "path")
		if stdout != "" || !strings.Contains(stderr, "not in a Git worktree") {
			t.Errorf("%s: stdout %q, stderr %q", dir, stdout, stderr)
		}
	}
}

func TestPathWorktrees(t *testing.T) {
	repo := gittest.New(t)
	t.Run("subdirectory", func(t *testing.T) {
		dir := repo.Subdir(t, "nested/dir")
		root := filepath.Join(rootWorktree(t, repo), ".tmp")
		assertPath(t, dir, root)
		marker, err := os.ReadFile(filepath.Join(root, ".gitignore"))
		if err != nil || string(marker) != "*\n" {
			t.Fatalf("marker = %q, %v", marker, err)
		}
		file := filepath.Join(root, "auth", "spec.md")
		assertPath(t, dir, file, "auth/./spec.md")
		assertExists(t, filepath.Dir(file))
		assertAbsent(t, file)
		folder := filepath.Join(root, "auth", "drafts")
		assertPath(t, dir, folder, "auth/drafts/")
		if info, err := os.Stat(folder); err != nil || !info.IsDir() {
			t.Fatalf("folder was not created: %v", err)
		}
	})
	t.Run("linked worktree", func(t *testing.T) {
		linked := repo.Worktree(t)
		assertPath(t, linked.Dir, filepath.Join(rootWorktree(t, linked), ".tmp"))
	})
	t.Run("submodule", func(t *testing.T) {
		sub := repo.Submodule(t)
		assertPath(t, sub.Dir, filepath.Join(rootWorktree(t, sub), ".tmp"))
	})
}

func TestPathRejectsInvalidNames(t *testing.T) {
	repo := gittest.New(t)
	for _, path := range []string{".", "../escape", "ok/../../escape", "/absolute", ".pins", "Upper"} {
		stdout, stderr := invoke(t, repo.Dir, 1, "path", path)
		if stdout != "" || stderr == "" {
			t.Errorf("%q: stdout %q, stderr %q", path, stdout, stderr)
		}
	}
	assertAbsent(t, filepath.Join(repo.Dir, ".tmp"))
}

func TestPathRejectsUnsafeStore(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, repo *gittest.Repo, root string)
	}{
		{"tracked entry", func(t *testing.T, repo *gittest.Repo, root string) {
			repo.Subdir(t, ".tmp")
			writeFile(t, filepath.Join(root, ".gitignore"), "*\n")
			writeFile(t, filepath.Join(root, "tracked"), "")
			repo.Git(t, "add", "-f", "--", ".tmp/tracked")
		}},
		{"missing marker", func(t *testing.T, repo *gittest.Repo, _ string) {
			repo.Subdir(t, ".tmp")
		}},
		{"extra pattern", func(t *testing.T, repo *gittest.Repo, root string) {
			repo.Subdir(t, ".tmp")
			writeFile(t, filepath.Join(root, ".gitignore"), "*\n!visible\n")
		}},
		{"marker symlink", func(t *testing.T, repo *gittest.Repo, root string) {
			repo.Subdir(t, ".tmp")
			marker := filepath.Join(t.TempDir(), "marker")
			writeFile(t, marker, "*\n")
			symlink(t, marker, filepath.Join(root, ".gitignore"))
		}},
		{"pins symlink", func(t *testing.T, repo *gittest.Repo, root string) {
			repo.Subdir(t, ".tmp")
			writeFile(t, filepath.Join(root, ".gitignore"), "*\n")
			symlink(t, filepath.Join(t.TempDir(), "missing"), filepath.Join(root, ".pins"))
		}},
		{"store symlink", func(t *testing.T, _ *gittest.Repo, root string) {
			outside := t.TempDir()
			writeFile(t, filepath.Join(outside, ".gitignore"), "*\n")
			symlink(t, outside, root)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := gittest.New(t)
			root := filepath.Join(repo.Dir, ".tmp")
			tc.setup(t, repo, root)
			stdout, stderr := invoke(t, repo.Dir, 2, "path", "new/")
			if stdout != "" || stderr == "" {
				t.Fatalf("stdout %q, stderr %q", stdout, stderr)
			}
			if tc.name == "missing marker" && (!strings.Contains(stderr, "rename") || !strings.Contains(stderr, ".gitignore")) {
				t.Errorf("expected adoption guidance, got %q", stderr)
			}
			assertAbsent(t, filepath.Join(root, "new"))
		})
	}
}

func TestPathRejectsSymlinkComponents(t *testing.T) {
	repo := gittest.New(t)
	root := filepath.Join(rootWorktree(t, repo), ".tmp")
	assertPath(t, repo.Dir, root)
	outside := t.TempDir()
	symlink(t, outside, filepath.Join(root, "linked"))
	symlink(t, filepath.Join(outside, "missing"), filepath.Join(root, "dangling"))
	for _, path := range []string{"linked/new/file.md", "dangling"} {
		stdout, stderr := invoke(t, repo.Dir, 1, "path", path)
		if stdout != "" || !strings.Contains(stderr, "symlink") {
			t.Errorf("%q: stdout %q, stderr %q", path, stdout, stderr)
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("%s was modified: %v, %v", outside, entries, err)
	}
}

func TestPathNegationKeepsStoreIgnored(t *testing.T) {
	repo := gittest.New(t)
	writeFile(t, filepath.Join(repo.Dir, ".gitignore"), "!/.tmp/\n")
	want := filepath.Join(rootWorktree(t, repo), ".tmp", "notes.md")
	stdout, stderr := invoke(t, repo.Dir, 0, "path", "notes.md")
	if stdout != want+"\n" || stderr != "" {
		t.Fatalf("stdout %q, stderr %q", stdout, stderr)
	}
	writeFile(t, want, "")
	if out := repo.Git(t, "status", "--porcelain", "-uall"); strings.Contains(out, ".tmp/") {
		t.Fatalf("store visible: %q", out)
	}
}

func TestPathConcurrentInitialization(t *testing.T) {
	repo := gittest.New(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			<-start
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), repo.Dir, []string{"path", "auth/spec.md"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
				t.Errorf("exit %d, stderr %q", code, &stderr)
			}
		})
	}
	close(start)
	wg.Wait()
}

func TestParseTreatsEverythingAfterDelimiterAsOperands(t *testing.T) {
	opts, err := processArgs([]string{"rm", "--", "--force", "--", "--help", "--version"})
	if err != nil || opts.force || !slices.Equal(opts.paths, []string{"--force", "--", "--help", "--version"}) {
		t.Fatalf("options = %+v, error = %v", opts, err)
	}
}
