package index

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeIgnoreTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func indexedRelPaths(t *testing.T, dbPath string) map[string]bool {
	t.Helper()
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rows, err := store.db.Query("SELECT rel_path FROM files ORDER BY rel_path")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	paths := make(map[string]bool)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		paths[filepath.ToSlash(p)] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestLoadIgnoreFileMissing(t *testing.T) {
	dir := t.TempDir()
	patterns, err := LoadIgnoreFile(dir)
	if err != nil {
		t.Fatalf("LoadIgnoreFile() unexpected error: %v", err)
	}
	if patterns != nil {
		t.Fatalf("LoadIgnoreFile() = %v, want nil", patterns)
	}
}

func TestLoadIgnoreFileParsing(t *testing.T) {
	dir := t.TempDir()
	content := "\xef\xbb\xbf# vendored code\r\n" +
		"\r\n" +
		"   third_party/vendored/**   \r\n" +
		"   # indented comment\n" +
		"prototypes/\n" +
		"  \n" +
		"generated.go\n"
	writeIgnoreTestFile(t, dir, IgnoreFileName, content)

	got, err := LoadIgnoreFile(dir)
	if err != nil {
		t.Fatalf("LoadIgnoreFile() unexpected error: %v", err)
	}
	want := []string{"third_party/vendored/**", "prototypes/", "generated.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadIgnoreFile() = %#v, want %#v", got, want)
	}
}

func TestLoadIgnoreFileUnreadableError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, IgnoreFileName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadIgnoreFile(dir); err == nil {
		t.Fatal("LoadIgnoreFile() expected error when .cymbalignore is a directory")
	}
}

func TestIgnoreFileMergesWithOptionsExcludeAndTracksLiveEdits(t *testing.T) {
	repo := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.db")

	writeIgnoreTestFile(t, repo, "keep.go", "package main\nfunc Keep() {}\n")
	writeIgnoreTestFile(t, repo, "from_flag.go", "package main\nfunc Flag() {}\n")
	writeIgnoreTestFile(t, repo, "from_file.go", "package main\nfunc File() {}\n")
	writeIgnoreTestFile(t, repo, "third_party/vendored/lib.go", "package vendored\nfunc Lib() {}\n")
	writeIgnoreTestFile(t, repo, IgnoreFileName, "# ignore vendored\nthird_party/vendored/**\n")

	if _, err := Index(repo, dbPath, Options{Workers: 1, Exclude: []string{"from_flag.go"}}); err != nil {
		t.Fatal(err)
	}
	got := indexedRelPaths(t, dbPath)
	if !got["keep.go"] || !got["from_file.go"] || got["from_flag.go"] || got["third_party/vendored/lib.go"] {
		t.Fatalf("initial indexed paths = %v", got)
	}

	// Verify meta.index_exclude stores only explicit Options.Exclude, not .cymbalignore patterns.
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	opts, err := loadIndexOptions(store)
	store.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opts.Exclude, []string{"from_flag.go"}) {
		t.Fatalf("stored index_exclude = %#v, want [\"from_flag.go\"]", opts.Exclude)
	}

	// Adding a pattern to .cymbalignore prunes matching files on EnsureFreshWithError.
	writeIgnoreTestFile(t, repo, IgnoreFileName, "third_party/vendored/**\nfrom_file.go\n")
	if _, err := EnsureFreshWithError(dbPath); err != nil {
		t.Fatal(err)
	}
	got = indexedRelPaths(t, dbPath)
	if !got["keep.go"] || got["from_file.go"] || got["from_flag.go"] || got["third_party/vendored/lib.go"] {
		t.Fatalf("after adding pattern, indexed paths = %v", got)
	}

	// Deleting .cymbalignore re-indexes those files while preserving Options.Exclude.
	if err := os.Remove(filepath.Join(repo, IgnoreFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureFreshWithError(dbPath); err != nil {
		t.Fatal(err)
	}
	got = indexedRelPaths(t, dbPath)
	if !got["keep.go"] || !got["from_file.go"] || !got["third_party/vendored/lib.go"] || got["from_flag.go"] {
		t.Fatalf("after removing .cymbalignore, indexed paths = %v", got)
	}
}

func TestIgnoreFileAppliesToScopedSubtreeIndex(t *testing.T) {
	repo := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.db")

	writeIgnoreTestFile(t, repo, "root.go", "package main\nfunc Root() {}\n")
	writeIgnoreTestFile(t, repo, "sub/keep.go", "package sub\nfunc Keep() {}\n")
	writeIgnoreTestFile(t, repo, "sub/skip.go", "package sub\nfunc Skip() {}\n")
	writeIgnoreTestFile(t, repo, IgnoreFileName, "sub/skip.go\n")

	if _, err := Index(repo, dbPath, Options{Workers: 1, Scope: filepath.Join(repo, "sub")}); err != nil {
		t.Fatal(err)
	}
	got := indexedRelPaths(t, dbPath)
	if !got["sub/keep.go"] || got["sub/skip.go"] {
		t.Fatalf("scoped indexed paths = %v", got)
	}
}

func TestIgnoreFileCarriesIntoGitWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("CYMBAL_CACHE_DIR", t.TempDir())
	t.Cleanup(CloseAll)

	mainRepo := t.TempDir()
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, string(out))
		}
	}

	writeIgnoreTestFile(t, mainRepo, "src/app.go", "package src\nfunc App() {}\n")
	writeIgnoreTestFile(t, mainRepo, "third_party/vendored/big.go", "package vendored\nfunc Big() {}\n")
	writeIgnoreTestFile(t, mainRepo, IgnoreFileName, "third_party/vendored/**\n")

	runGit(mainRepo, "init", "-q", "-b", "main")
	runGit(mainRepo, "add", ".")
	runGit(mainRepo, "-c", "user.name=Cymbal Test", "-c", "user.email=cymbal@example.invalid", "commit", "-q", "-m", "init")

	wtDir := filepath.Join(t.TempDir(), "wt")
	runGit(mainRepo, "worktree", "add", "-q", "-b", "feat/wt", wtDir)
	t.Cleanup(func() {
		_ = exec.Command("git", "-C", mainRepo, "worktree", "remove", "--force", wtDir).Run()
	})

	// Index the worktree with no CLI/Options excludes.
	if _, err := Index(wtDir, "", Options{Workers: 1}); err != nil {
		t.Fatal(err)
	}
	wtDB, err := RepoDBPath(wtDir)
	if err != nil {
		t.Fatal(err)
	}
	got := indexedRelPaths(t, wtDB)
	if !got["src/app.go"] || got["third_party/vendored/big.go"] {
		t.Fatalf("worktree indexed paths = %v, want src/app.go only", got)
	}

	// EnsureFreshWithError on the worktree DB continues to honor .cymbalignore.
	if _, err := EnsureFreshWithError(wtDB); err != nil {
		t.Fatal(err)
	}
	got = indexedRelPaths(t, wtDB)
	if !got["src/app.go"] || got["third_party/vendored/big.go"] {
		t.Fatalf("worktree indexed paths after refresh = %v, want src/app.go only", got)
	}
}
