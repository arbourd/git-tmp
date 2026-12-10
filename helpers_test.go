package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arbourd/git-tmp/internal/gittest"
)

func invoke(t *testing.T, dir string, want int, args ...string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if got := run(t.Context(), dir, args, &stdout, &stderr); got != want {
		t.Fatalf("%v in %s: exit %d, want %d, stdout %q, stderr %q", args, dir, got, want, &stdout, &stderr)
	}
	return stdout.String(), stderr.String()
}

func assertPath(t *testing.T, dir, want string, args ...string) {
	t.Helper()
	stdout, stderr := invoke(t, dir, 0, append([]string{"path"}, args...)...)
	if stdout != want+"\n" || stderr != "" {
		t.Fatalf("stdout %q, want %q, stderr %q", stdout, want+"\n", stderr)
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func listJSON(t *testing.T, repo *gittest.Repo, flags ...string) ([]map[string]any, string) {
	t.Helper()
	stdout, stderr := invoke(t, repo.Dir, 0, append([]string{"ls", "--json"}, flags...)...)
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil || rows == nil {
		t.Fatalf("stdout %q, stderr %q, decode %v", stdout, stderr, err)
	}
	return rows, stderr
}

func makeStore(t *testing.T, repo *gittest.Repo) string {
	t.Helper()
	root, stderr := invoke(t, repo.Dir, 0, "path")
	if stderr != "" {
		t.Fatal(stderr)
	}
	return strings.TrimSuffix(root, "\n")
}

func setTime(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func fakeTrash(t *testing.T, root string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := filepath.Join(bin, "trash")
	writeFile(t, script, `#!/bin/sh
case "$1" in
  "$GIT_TMP_TEST_TRASH_ROOT"/*) ;;
  *) printf '%s\n' 'outside fixture' >&2; exit 2 ;;
esac
printf '%s\n' "$1" >> "$GIT_TMP_TEST_TRASH_LOG"
case "$1" in
  */fail) printf '%s\n' 'intentional failure' >&2; exit 1 ;;
esac
exec /bin/rm -rf -- "$1"
`)
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_TMP_TEST_TRASH_LOG", log)
	t.Setenv("GIT_TMP_TEST_TRASH_ROOT", root)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func rootWorktree(t *testing.T, repo *gittest.Repo) string {
	t.Helper()
	return repo.Git(t, "rev-parse", "--show-toplevel")
}

func assertAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected %s to be absent: %v", path, err)
	}
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}
