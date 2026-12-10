package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/arbourd/git-tmp/internal/gittest"
	"github.com/arbourd/git-tmp/internal/store"
)

func TestListWithoutStore(t *testing.T) {
	repo := gittest.New(t)
	stdout, stderr := invoke(t, repo.Dir, 0)
	if stdout != "" || stderr != "" {
		t.Fatalf("stdout %q, stderr %q", stdout, stderr)
	}
	stdout, stderr = invoke(t, repo.Dir, 0, "ls", "--json")
	if stdout != "[]\n" || stderr != "" {
		t.Fatalf("stdout %q, stderr %q", stdout, stderr)
	}
	assertAbsent(t, filepath.Join(repo.Dir, ".tmp"))
}

func TestListEntries(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	old := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	fresh := old.Add(time.Hour)
	repo.Subdir(t, ".tmp/folder/nested")
	repo.Subdir(t, ".tmp/empty")
	writeFile(t, filepath.Join(root, "file.md"), "notes")
	writeFile(t, filepath.Join(root, "folder", "file.md"), "notes")
	writeFile(t, filepath.Join(root, "folder", "nested", "file.md"), "notes")
	for _, name := range []string{"file.md", "folder", "folder/file.md", "empty"} {
		setTime(t, filepath.Join(root, name), old)
	}
	setTime(t, filepath.Join(root, "folder", "nested", "file.md"), fresh)

	rows, stderr := listJSON(t, repo)
	if len(rows) != 3 || stderr != "" {
		t.Fatalf("rows = %v, stderr %q", rows, stderr)
	}
	for i, want := range []struct {
		name  string
		dir   bool
		when  time.Time
		files int
	}{{"empty", true, old, 0}, {"file.md", false, old, 1}, {"folder", true, fresh, 2}} {
		row := rows[i]
		if len(row) != 6 || row["name"] != want.name || row["dir"] != want.dir ||
			row["modified"] != want.when.Format(time.RFC3339) || row["files"] != float64(want.files) ||
			row["pinned"] != false || row["path"] != filepath.Join(root, want.name) {
			t.Errorf("row = %v, want %+v", row, want)
		}
	}
	stdout, stderr := invoke(t, repo.Dir, 0)
	if !strings.Contains(stdout, "file.md") || stderr != "" {
		t.Fatalf("stdout %q, stderr %q", stdout, stderr)
	}
}

func TestPinsSortedIdempotentAndStale(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	repo.Subdir(t, ".tmp/auth")
	repo.Subdir(t, ".tmp/old")
	writeFile(t, filepath.Join(root, "auth", "spec.md"), "")
	writeFile(t, filepath.Join(root, "zeta"), "")
	for _, args := range [][]string{
		{"pin", "zeta"}, {"pin", "auth/./spec.md"}, {"pin", "auth/spec.md"}, {"unpin", "auth/other.md"},
	} {
		invoke(t, repo.Dir, 0, args...)
	}
	pins := filepath.Join(root, ".pins")
	got, err := os.ReadFile(pins)
	if err != nil || string(got) != "auth/spec.md\nzeta\n" {
		t.Fatalf("pins = %q, %v", got, err)
	}
	writeFile(t, pins, "auth/spec.md\nold/missing.md\nzeta\n")
	rows, stderr := listJSON(t, repo)
	if len(rows) != 3 || rows[0]["pinned"] != true || rows[1]["pinned"] != false || rows[2]["pinned"] != true || stderr != "" {
		t.Fatalf("rows = %v, stderr %q", rows, stderr)
	}
	invoke(t, repo.Dir, 0, "unpin", "auth/spec.md")
	rows, stderr = listJSON(t, repo)
	if len(rows) == 0 || rows[0]["pinned"] != false || stderr != "" {
		t.Fatalf("rows = %v, stderr %q", rows, stderr)
	}
}

func TestRemoveProtectsPinsAndCleansUp(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "keep"), "")
	repo.Subdir(t, ".tmp/auth")
	repo.Subdir(t, ".tmp/drafts")
	writeFile(t, filepath.Join(root, "drafts", "spec.md"), "")
	symlink(t, outside, filepath.Join(root, "drafts", "link"))
	invoke(t, repo.Dir, 0, "pin", "auth")
	invoke(t, repo.Dir, 0, "pin", "drafts/spec.md")
	log := fakeTrash(t, root)
	_, stderr := invoke(t, repo.Dir, 1, "rm", "auth", "drafts")
	if !strings.Contains(stderr, "auth") || !strings.Contains(stderr, "drafts") {
		t.Fatal(stderr)
	}
	assertAbsent(t, log)
	invoke(t, repo.Dir, 0, "rm", "--force", "auth", "drafts")
	for _, name := range []string{"auth", "drafts"} {
		assertAbsent(t, filepath.Join(root, name))
	}
	assertExists(t, filepath.Join(outside, "keep"))
	pins, err := os.ReadFile(filepath.Join(root, ".pins"))
	if err != nil || len(pins) != 0 {
		t.Fatalf("pins = %q, %v", pins, err)
	}
}

func TestRemoveContinuesAfterFailure(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	for _, name := range []string{"fail", "success"} {
		writeFile(t, filepath.Join(root, name), "")
		invoke(t, repo.Dir, 0, "pin", name)
	}
	fakeTrash(t, root)
	_, stderr := invoke(t, repo.Dir, 1, "rm", "--force", "fail", "missing", "success")
	if !strings.Contains(stderr, "intentional failure") || !strings.Contains(stderr, "missing") {
		t.Fatal(stderr)
	}
	assertExists(t, filepath.Join(root, "fail"))
	assertAbsent(t, filepath.Join(root, "success"))
	pins, err := os.ReadFile(filepath.Join(root, ".pins"))
	if err != nil || string(pins) != "fail\n" {
		t.Fatalf("pins = %q, %v", pins, err)
	}
}

func TestPruneCutoffAndPins(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	fakeTrash(t, root)
	now := time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)
	cutoff := now.Add(-48 * time.Hour)
	for _, name := range []string{"cutoff", "older", "drafts", "protected"} {
		path := filepath.Join(root, name)
		if name == "drafts" || name == "protected" {
			repo.Subdir(t, ".tmp/"+name)
			path = filepath.Join(path, "notes.md")
		}
		writeFile(t, path, "")
		when := cutoff
		if name != "cutoff" {
			when = when.Add(-time.Second)
		}
		setTime(t, path, when)
	}
	invoke(t, repo.Dir, 0, "pin", "protected/notes.md")

	var plan []string
	var warnings []error
	prune := func(dry bool) {
		t.Helper()
		err := store.Prune(t.Context(), rootWorktree(t, repo), "2d", dry, func() time.Time { return now }, func(path string) error {
			plan = append(plan, path)
			return nil
		}, func(err error) { warnings = append(warnings, err) })
		if err != nil || len(warnings) != 0 {
			t.Fatalf("prune: %v, warnings %v", err, warnings)
		}
	}

	prune(true)
	want := []string{filepath.Join(root, "drafts"), filepath.Join(root, "older")}
	if !slices.Equal(plan, want) {
		t.Fatalf("plan = %v, want %v", plan, want)
	}
	for _, path := range want {
		assertExists(t, path)
	}

	prune(false)
	for _, name := range []string{"cutoff", "protected"} {
		assertExists(t, filepath.Join(root, name))
	}
	for _, name := range []string{"drafts", "older"} {
		assertAbsent(t, filepath.Join(root, name))
	}
}

func TestListAllWorktrees(t *testing.T) {
	repo := gittest.New(t)
	detached := repo.Worktree(t)
	empty := repo.Worktree(t)
	branch := rootWorktree(t, repo)
	branchName := repo.Git(t, "symbolic-ref", "--short", "HEAD")
	detachedPath := rootWorktree(t, detached)
	repo.Git(t, "worktree", "lock", "--reason", "locked for test", detached.Dir)

	root := makeStore(t, repo)
	linkedRoot := makeStore(t, detached)
	for _, file := range []string{"z.md", "a.md"} {
		writeFile(t, filepath.Join(root, file), "")
	}
	writeFile(t, filepath.Join(linkedRoot, "a.md"), "")
	invoke(t, detached.Dir, 0, "pin", "a.md")

	rows, stderr := listJSON(t, repo, "--all")
	if len(rows) != 3 || stderr != "" {
		t.Fatalf("rows = %v, stderr %q", rows, stderr)
	}
	for i, want := range []struct {
		tree, branch, name string
		pinned             bool
	}{{branch, branchName, "a.md", false}, {branch, branchName, "z.md", false}, {detachedPath, "", "a.md", true}} {
		row := rows[i]
		if len(row) != 8 || row["worktree"] != want.tree || row["branch"] != want.branch ||
			row["name"] != want.name || row["pinned"] != want.pinned {
			t.Errorf("row = %v, want %+v", row, want)
		}
	}
	text, stderr := invoke(t, detached.Dir, 0, "ls", "--all")
	if !strings.Contains(text, branchName) || !strings.Contains(text, detachedPath) || stderr != "" {
		t.Fatalf("table %q, stderr %q", text, stderr)
	}
	assertAbsent(t, filepath.Join(empty.Dir, ".tmp"))
}

func TestListSkipsUnreadableEntry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read the restricted fixture")
	}
	repo := gittest.New(t)
	root := makeStore(t, repo)
	blocked := repo.Subdir(t, ".tmp/blocked")
	writeFile(t, filepath.Join(blocked, "notes.md"), "")
	writeFile(t, filepath.Join(root, "visible.md"), "")
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(blocked, 0o755); err != nil {
			t.Error(err)
		}
	})

	rows, stderr := listJSON(t, repo)
	if len(rows) != 1 || rows[0]["name"] != "visible.md" ||
		!strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "blocked") {
		t.Fatalf("rows = %v, stderr %q", rows, stderr)
	}
}

func TestPruneContinuesAfterTrashFailure(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	fakeTrash(t, root)
	for _, name := range []string{"fail", "success"} {
		path := filepath.Join(root, name)
		writeFile(t, path, "")
		setTime(t, path, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC))
	}
	_, stderr := invoke(t, repo.Dir, 1, "prune")
	if !strings.Contains(stderr, "intentional failure") {
		t.Fatal(stderr)
	}
	assertExists(t, filepath.Join(root, "fail"))
	assertAbsent(t, filepath.Join(root, "success"))
}

func TestMutationsRejectLinksAndUnmanagedStores(t *testing.T) {
	repo := gittest.New(t)
	repo.Subdir(t, ".tmp")
	root := filepath.Join(rootWorktree(t, repo), ".tmp")
	fakeTrash(t, root)
	writeFile(t, filepath.Join(root, "notes.md"), "")
	invoke(t, repo.Dir, 2, "rm", "notes.md")
	invoke(t, repo.Dir, 2, "pin", "notes.md")
	invoke(t, repo.Dir, 2, "prune")
	writeFile(t, filepath.Join(root, ".gitignore"), "*\n")
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep")
	writeFile(t, keep, "")
	symlink(t, outside, filepath.Join(root, "link"))
	for _, args := range [][]string{{"rm", "link"}, {"rm", "link/keep"}, {"pin", "link"}} {
		_, stderr := invoke(t, repo.Dir, 1, args...)
		if !strings.Contains(stderr, "symlink") {
			t.Errorf("%v: %s", args, stderr)
		}
	}
	assertExists(t, keep)
}

func TestRemoveProtectsCaseFoldedPinsAndCleansUp(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	repo.Subdir(t, ".tmp/auth/drafts")
	writeFile(t, filepath.Join(root, "auth/drafts/spec.md"), "")
	invoke(t, repo.Dir, 0, "pin", "auth/drafts/spec.md")
	log := fakeTrash(t, root)
	for _, target := range []string{"auth/drafts/SPEC.md", "auth/DRAFTS"} {
		_, stderr := invoke(t, repo.Dir, 1, "rm", target)
		if !strings.Contains(stderr, "path is pinned") {
			t.Fatal(stderr)
		}
	}
	assertAbsent(t, log)
	pins := filepath.Join(root, ".pins")
	writeFile(t, pins, "auth/DRAFTS/spec.md\nauth/drafts/spec.md\n")
	invoke(t, repo.Dir, 0, "rm", "--force", "auth/drafts")
	if data, err := os.ReadFile(pins); err != nil || len(data) != 0 {
		t.Fatalf("pins = %q, %v", data, err)
	}
}

func TestScanSkipsTopLevelSymlinks(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	outside := t.TempDir()
	link := filepath.Join(root, "link")
	symlink(t, outside, link)
	fakeTrash(t, root)

	for _, args := range [][]string{{"ls"}, {"prune", "--older", "0s"}} {
		stdout, stderr := invoke(t, repo.Dir, 0, args...)
		if stdout != "" || !strings.Contains(stderr, link) ||
			!strings.Contains(stderr, "symlinks are not supported; remove it by hand") {
			t.Errorf("%v: stdout %q, stderr %q", args, stdout, stderr)
		}
		if target, err := os.Readlink(link); err != nil || target != outside {
			t.Fatalf("link target = %q, %v", target, err)
		}
	}
}

func TestPinMissingPath(t *testing.T) {
	for _, state := range []string{"without store", "with store"} {
		t.Run(state, func(t *testing.T) {
			repo := gittest.New(t)
			if state == "with store" {
				makeStore(t, repo)
			}
			stdout, stderr := invoke(t, repo.Dir, 1, "pin", "auth/x.md")
			if stdout != "" || stderr != "error: pin \"auth/x.md\": no such file or folder in .tmp/\n" {
				t.Fatalf("stdout %q, stderr %q", stdout, stderr)
			}
		})
	}
}

func TestListAllSkipsOtherUnsafeStore(t *testing.T) {
	repo := gittest.New(t)
	safe := repo.Worktree(t)
	unsafeStore := filepath.Join(rootWorktree(t, repo), ".tmp")
	symlink(t, t.TempDir(), unsafeStore)
	writeFile(t, filepath.Join(makeStore(t, safe), "notes.md"), "")

	stdout, stderr := invoke(t, safe.Dir, 0, "ls", "--all", "--json")
	var rows []listedEntry
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil || len(rows) != 1 || rows[0].Name != "notes.md" {
		t.Fatalf("rows = %+v, error = %v", rows, err)
	}
	if !strings.HasPrefix(stderr, "warning:") || !strings.Contains(stderr, rootWorktree(t, repo)) ||
		!strings.Contains(stderr, "unsafe store") {
		t.Fatalf("stderr %q", stderr)
	}

	stdout, stderr = invoke(t, repo.Dir, 2, "ls", "--all", "--json")
	if stdout != "" || !strings.Contains(stderr, "unsafe store") {
		t.Fatalf("stdout %q, stderr %q", stdout, stderr)
	}
}

func TestPruneAge(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	fakeTrash(t, root)
	old := filepath.Join(root, "old.md")
	recent := filepath.Join(root, "recent.md")
	now := time.Now()
	writeFile(t, old, "")
	writeFile(t, recent, "")
	setTime(t, old, now.Add(-73*time.Hour))
	setTime(t, recent, now.Add(-71*time.Hour))

	_, stderr := invoke(t, repo.Dir, 0, "prune")
	if stderr != "" {
		t.Fatal(stderr)
	}
	assertAbsent(t, old)
	assertExists(t, recent)

	repo.Git(t, "config", "tmp.pruneAge", "2d")
	stdout, stderr := invoke(t, repo.Dir, 0, "prune", "-n")
	if stdout != recent+"\n" || stderr != "" {
		t.Fatalf("configured plan = %q, stderr %q", stdout, stderr)
	}
	assertExists(t, recent)
	for _, age := range []string{"1w", "72h"} {
		stdout, stderr := invoke(t, repo.Dir, 0, "prune", "-n", "--older", age)
		if stdout != "" || stderr != "" {
			t.Fatalf("override %q plan = %q, stderr %q", age, stdout, stderr)
		}
	}
}

func TestListAndPruneProtectCaseFoldedEntry(t *testing.T) {
	repo := gittest.New(t)
	root := makeStore(t, repo)
	upper := filepath.Join(root, "NOTES.md")
	lower := filepath.Join(root, "notes.md")
	writeFile(t, upper, "")
	writeFile(t, lower, "")
	invoke(t, repo.Dir, 0, "pin", "notes.md")
	setTime(t, upper, time.Now().Add(-48*time.Hour))
	fakeTrash(t, root)

	rows, stderr := listJSON(t, repo)
	i := slices.IndexFunc(rows, func(row map[string]any) bool { return row["name"] == "NOTES.md" })
	if i < 0 || rows[i]["pinned"] != true || stderr != "" {
		t.Fatalf("rows = %v, stderr %q", rows, stderr)
	}
	invoke(t, repo.Dir, 0, "prune", "--older", "1d")
	assertExists(t, upper)
}
