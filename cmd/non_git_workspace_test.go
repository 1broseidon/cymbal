package cmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1broseidon/cymbal/index"
	"github.com/spf13/cobra"
)

func newNonGitWorkspaceFixture(t *testing.T) (cacheDir, ws, plainDir, deepDir, subDir, wsDB string) {
	t.Helper()

	cacheDir = t.TempDir()
	t.Setenv("CYMBAL_CACHE_DIR", cacheDir)
	t.Setenv("CYMBAL_DB", "")

	ws = filepath.Join(t.TempDir(), "ws")
	plainDir = filepath.Join(ws, "plain")
	deepDir = filepath.Join(plainDir, "deep")
	subDir = filepath.Join(ws, "sub")

	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeFile(t, ws, "plain/a.go", `package plain

type Runner interface {
	Run()
}

type Worker struct{}

func (Worker) Run() {
	PlainFn()
}

func PlainFn() {}
`)
	writeFile(t, ws, "sub/b.go", `package sub

func SubFn() {}
`)
	runGit(t, subDir, "init")
	runGit(t, subDir, "add", ".")
	runGit(t, subDir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "init")

	runIndexOnPath(t, ws)

	var err error
	wsDB, err = index.RepoDBPath(ws)
	if err != nil {
		t.Fatalf("RepoDBPath(ws): %v", err)
	}
	return cacheDir, ws, plainDir, deepDir, subDir, wsDB
}

func runIndexOnPath(t *testing.T, target string) {
	t.Helper()
	cmd := commandWithDB("")
	cmd.Flags().IntP("workers", "w", 1, "")
	cmd.Flags().BoolP("force", "f", false, "")
	cmd.Flags().StringArray("exclude", nil, "")
	cmd.Flags().Bool("include-generated", false, "")
	cmd.Flags().Bool("include-large-files", false, "")
	_, _, err := captureProcessOutput(t, func() error {
		return indexCmd.RunE(cmd, []string{target})
	})
	if err != nil {
		t.Fatalf("index %s: %v", target, err)
	}
}

func countIndexDBs(t *testing.T, cacheDir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(cacheDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "index.db" {
			found = append(found, path)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("walk cache %s: %v", cacheDir, err)
	}
	return found
}

func newStructureTestCommand(dbPath string) *cobra.Command {
	cmd := commandWithDB(dbPath)
	cmd.Flags().IntP("limit", "n", 10, "")
	return cmd
}

func newInvestigateTestCommand(dbPath string) *cobra.Command {
	cmd := commandWithDB(dbPath)
	addStdinFlag(cmd)
	addResolveScopeFlag(cmd)
	return cmd
}

func newLsAllFlagsTestCommand(dbPath string) *cobra.Command {
	cmd := newLsTestCommand(dbPath)
	cmd.Flags().Bool("names", false, "")
	cmd.Flags().String("lang", "", "")
	cmd.Flags().Bool("null", false, "")
	return cmd
}

func TestNonGitWorkspaceQueriesAndSingleDB(t *testing.T) {
	defer index.CloseAll()
	cacheDir, ws, _, deepDir, _, _ := newNonGitWorkspaceFixture(t)

	const noIndexNeedle = "no index for this directory"

	for _, tc := range []struct {
		name      string
		dir       string
		plainFile string
		subFile   string
	}{
		{name: "workspace_root", dir: ws, plainFile: "plain/a.go", subFile: "sub/b.go"},
		{name: "nested_subdir", dir: deepDir, plainFile: "../a.go", subFile: "../../sub/b.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withWorkingDir(t, tc.dir, func() {
				out, _, err := captureProcessOutput(t, func() error {
					return searchCmd.RunE(newSearchTestCommand(""), []string{"SubFn"})
				})
				if err != nil {
					t.Fatalf("search SubFn: %v", err)
				}
				requireOutputContains(t, out, "SubFn")

				if _, _, err := captureProcessOutput(t, func() error {
					return showCmd.RunE(newShowTestCommand(""), []string{"PlainFn"})
				}); err != nil {
					t.Fatalf("show symbol: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return showCmd.RunE(newShowTestCommand(""), []string{tc.plainFile})
				}); err != nil {
					t.Fatalf("show plain file: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return showCmd.RunE(newShowTestCommand(""), []string{tc.subFile})
				}); err != nil {
					t.Fatalf("show sub file: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return outlineCmd.RunE(newOutlineTestCommand(""), []string{"plain/a.go"})
				}); err != nil {
					t.Fatalf("outline: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return structureCmd.RunE(newStructureTestCommand(""), nil)
				}); err != nil {
					t.Fatalf("structure: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return refsCmd.RunE(newRefsTestCommand(""), []string{"PlainFn"})
				}); err != nil {
					t.Fatalf("refs: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return impactCmd.RunE(newImpactTestCommand(""), []string{"PlainFn"})
				}); err != nil {
					t.Fatalf("impact: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return traceCmd.RunE(newTraceTestCommand(""), []string{"Run"})
				}); err != nil {
					t.Fatalf("trace: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return implsCmd.RunE(newImplsTestCommand(""), []string{"Runner"})
				}); err != nil {
					t.Fatalf("impls: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return investigateCmd.RunE(newInvestigateTestCommand(""), []string{"PlainFn"})
				}); err != nil {
					t.Fatalf("investigate: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return contextCmd.RunE(newContextTestCommand(""), []string{"PlainFn"})
				}); err != nil {
					t.Fatalf("context: %v", err)
				}

				lsStatsCmd := newLsAllFlagsTestCommand("")
				setTestFlag(t, lsStatsCmd, "stats", "true")
				if _, _, err := captureProcessOutput(t, func() error {
					return lsCmd.RunE(lsStatsCmd, nil)
				}); err != nil {
					t.Fatalf("ls --stats: %v", err)
				}

				lsNamesCmd := newLsAllFlagsTestCommand("")
				setTestFlag(t, lsNamesCmd, "names", "true")
				if _, _, err := captureProcessOutput(t, func() error {
					return lsCmd.RunE(lsNamesCmd, nil)
				}); err != nil {
					t.Fatalf("ls --names: %v", err)
				}

				if _, _, err := captureProcessOutput(t, func() error {
					return importersCmd.RunE(newImportersTestCommand(""), []string{"plain/a.go"})
				}); err != nil && strings.Contains(err.Error(), noIndexNeedle) {
					t.Fatalf("importers returned no-index error: %v", err)
				}
			})
		})
	}

	dbs := countIndexDBs(t, cacheDir)
	if len(dbs) != 1 {
		t.Fatalf("expected exactly 1 index.db in cache, got %d: %v", len(dbs), dbs)
	}
}

func TestUnindexedNonGitDirectoryErrorsWithoutCreatingDB(t *testing.T) {
	defer index.CloseAll()
	cacheDir := t.TempDir()
	t.Setenv("CYMBAL_CACHE_DIR", cacheDir)
	t.Setenv("CYMBAL_DB", "")

	unindexed := t.TempDir()
	const wantErr = "no index for this directory: not inside a git repository and no parent directory is indexed; run 'cymbal index <path>'"

	withWorkingDir(t, unindexed, func() {
		if got := getDBPath(commandWithDB("")); got != "" {
			t.Fatalf("getDBPath = %q, want empty", got)
		}
		_, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(""), []string{"Anything"})
		})
		if err == nil || err.Error() != wantErr {
			t.Fatalf("search err = %v, want %q", err, wantErr)
		}
	})

	if dbs := countIndexDBs(t, cacheDir); len(dbs) != 0 {
		t.Fatalf("expected 0 DBs in cache, got %v", dbs)
	}
}

func TestNonGitWorkspaceNearestIndexedAncestorWins(t *testing.T) {
	defer index.CloseAll()
	_, _, plainDir, deepDir, _, _ := newNonGitWorkspaceFixture(t)

	runIndexOnPath(t, plainDir)

	withWorkingDir(t, deepDir, func() {
		out, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(""), []string{"PlainFn"})
		})
		if err != nil {
			t.Fatalf("search PlainFn from deepDir: %v", err)
		}
		requireOutputContains(t, out, "PlainFn")

		_, _, err = captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(""), []string{"SubFn"})
		})
		if err == nil {
			t.Fatal("expected SubFn not to be found in plainDir index")
		}
	})
}

func TestNonGitWorkspaceGitSubRepoWins(t *testing.T) {
	defer index.CloseAll()
	_, _, _, _, subDir, wsDB := newNonGitWorkspaceFixture(t)

	subDB, err := index.RepoDBPath(subDir)
	if err != nil {
		t.Fatalf("RepoDBPath(subDir): %v", err)
	}
	if subDB == wsDB {
		t.Fatalf("expected distinct DB paths for ws and sub")
	}

	withWorkingDir(t, subDir, func() {
		if got := getDBPath(commandWithDB("")); got != subDB {
			t.Fatalf("getDBPath from git sub-repo = %q, want %q", got, subDB)
		}
		out, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(""), []string{"SubFn"})
		})
		if err != nil {
			t.Fatalf("search SubFn from subDir: %v", err)
		}
		requireOutputContains(t, out, "SubFn")
	})
}

func TestExplicitDBFlagFromNonGitAndGitDirs(t *testing.T) {
	defer index.CloseAll()
	_, _, _, _, subDir, wsDB := newNonGitWorkspaceFixture(t)
	unrelatedNonGit := t.TempDir()

	// Existing DB with repo_root works from an unrelated non-git directory.
	withWorkingDir(t, unrelatedNonGit, func() {
		out, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(wsDB), []string{"PlainFn"})
		})
		if err != nil {
			t.Fatalf("search -d wsDB from unrelated non-git dir: %v", err)
		}
		requireOutputContains(t, out, "PlainFn")
	})

	// Missing DB from a non-git directory errors and does not create the file.
	missingDB := filepath.Join(t.TempDir(), "missing.db")
	withWorkingDir(t, unrelatedNonGit, func() {
		_, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(missingDB), []string{"PlainFn"})
		})
		if err == nil || !strings.Contains(err.Error(), "cannot locate a repository to initialize the index") {
			t.Fatalf("search -d missingDB err = %v, want cannot locate repository", err)
		}
	})
	if _, err := os.Stat(missingDB); !os.IsNotExist(err) {
		t.Fatalf("expected missingDB not to exist, stat err = %v", err)
	}

	// Missing DB from inside a git repo still auto-builds.
	gitMissingDB := filepath.Join(t.TempDir(), "git-auto.db")
	withWorkingDir(t, subDir, func() {
		out, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(gitMissingDB), []string{"SubFn"})
		})
		if err != nil {
			t.Fatalf("search -d gitMissingDB from git repo: %v", err)
		}
		requireOutputContains(t, out, "SubFn")
	})
	if _, err := os.Stat(gitMissingDB); err != nil {
		t.Fatalf("expected gitMissingDB to be created, stat err = %v", err)
	}
}

func TestNonGitWorkspaceViaSymlink(t *testing.T) {
	defer index.CloseAll()
	_, ws, _, _, _, _ := newNonGitWorkspaceFixture(t)

	linkPath := filepath.Join(t.TempDir(), "ws-link")
	if err := os.Symlink(ws, linkPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	withWorkingDir(t, linkPath, func() {
		out, _, err := captureProcessOutput(t, func() error {
			return searchCmd.RunE(newSearchTestCommand(""), []string{"PlainFn"})
		})
		if err != nil {
			t.Fatalf("search via symlinked workspace: %v", err)
		}
		requireOutputContains(t, out, "PlainFn")
	})
}

func TestShowFileInUnindexedExternalRepoPreservesReadWithoutCreatingDB(t *testing.T) {
	defer index.CloseAll()
	cacheDir := t.TempDir()
	t.Setenv("CYMBAL_CACHE_DIR", cacheDir)
	t.Setenv("CYMBAL_DB", "")

	repoA := filepath.Join(t.TempDir(), "repo-a")
	repoB := filepath.Join(t.TempDir(), "repo-b")
	writeFile(t, repoA, "a.go", "package a\nfunc A() {}\n")
	writeFile(t, repoB, "b.go", "package b\nfunc ExternalB() {}\n")
	for _, dir := range []string{repoA, repoB} {
		runGit(t, dir, "init")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "init")
	}
	runIndexOnPath(t, repoA)

	withWorkingDir(t, repoA, func() {
		out, _, err := captureProcessOutput(t, func() error {
			return showCmd.RunE(newShowTestCommand(""), []string{filepath.Join(repoB, "b.go")})
		})
		if err != nil {
			t.Fatalf("show external unindexed repo file: %v", err)
		}
		requireOutputContains(t, out, "ExternalB")
	})

	if dbs := countIndexDBs(t, cacheDir); len(dbs) != 1 {
		t.Fatalf("expected only repoA DB in cache, got %d: %v", len(dbs), dbs)
	}
}
