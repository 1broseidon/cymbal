package index

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1broseidon/cymbal/internal/pathmatch"
	"github.com/1broseidon/cymbal/lang"
	"github.com/1broseidon/cymbal/parser"
	"github.com/1broseidon/cymbal/symbols"
	"github.com/1broseidon/cymbal/walker"
)

// Options controls indexing behavior.
type Options struct {
	Workers           int
	Force             bool
	Exclude           []string
	IncludeGenerated  bool
	IncludeLargeFiles bool
	Scope             string // if set, only index/prune files under this subtree
}

// Stats reports indexing results.
type Stats struct {
	FilesIndexed  int
	FilesSkipped  int // unchanged (mtime match)
	FilesUnsup    int // unsupported language
	FilesExcluded int // path/default exclude rules
	BytesExcluded int64
	ParseErrors   int // parser.ParseFile failures
	WriteErrors   int // DB write failures
	SymbolsFound  int
	StaleRemoved  int
	Errors        int // total errors (ParseErrors + WriteErrors)
}

// SearchQuery defines a search request.
type SearchQuery struct {
	Text       string
	Kind       string
	Language   string
	Exact      bool
	IgnoreCase bool
	Limit      int
	Paths      PathFilter
}

// TextResult holds a text search match.
type TextResult struct {
	File    string `json:"file"`
	RelPath string `json:"rel_path"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// RepoStatsResult holds repo overview data.
type RepoStatsResult struct {
	Path        string         `json:"path"`
	FileCount   int            `json:"file_count"`
	SymbolCount int            `json:"symbol_count"`
	Languages   map[string]int `json:"languages"`
}

// cymbalDir returns the base directory for cymbal data.
// Prefers os.UserCacheDir (%LOCALAPPDATA% on Windows, ~/.cache on Linux,
// ~/Library/Caches on macOS), falls back to ~/.cymbal.
func cymbalDir() (string, error) {
	if d := strings.TrimSpace(os.Getenv("CYMBAL_CACHE_DIR")); d != "" {
		return filepath.Join(d, "cymbal"), nil
	}
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "cymbal"), nil
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".cymbal"), nil
	}
	return "", fmt.Errorf("cannot determine home or cache directory")
}

// RepoDBPath computes the per-repo database path: <cymbalDir>/repos/<hash>/index.db
// where hash is the first 16 hex chars of SHA-256 of the absolute repo root path.
func RepoDBPath(repoRoot string) (string, error) {
	base, err := cymbalDir()
	if err != nil {
		return "", err
	}
	repoRoot = canonicalPath(repoRoot)
	h := sha256.Sum256([]byte(repoRoot))
	hash := hex.EncodeToString(h[:8]) // 16 hex chars
	return filepath.Join(base, "repos", hash, "index.db"), nil
}

// WorktreeInfo describes one entry from `git worktree list --porcelain`.
// Path is the absolute working-tree path. Branch is the short branch name
// without `refs/heads/` prefix, or empty when detached. IsBare is true for
// the bare main repository entry.
type WorktreeInfo struct {
	Path   string
	Branch string
	IsBare bool
}

// RepoCommonDir returns the absolute path of git's "common dir" for the repo
// rooted at repoRoot — the directory that holds shared refs/objects across
// all worktrees of the same logical repository.
//
// For a regular checkout this is `<repoRoot>/.git`. For a worktree it points
// back into the main repo's `.git` directory, which is the signal callers
// use to detect worktree relationships.
//
// Returns an empty string and a nil error when git is unavailable or the
// path isn't inside a git repository — callers treat that as "no
// federation possible," not a hard failure.
func RepoCommonDir(repoRoot string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil //nolint:nilerr // git unavailable means no federation, not an error
	}
	cmd := exec.Command("git", "-C", repoRoot, "rev-parse", "--git-common-dir")
	out, err := cmd.Output()
	if err != nil {
		return "", nil //nolint:nilerr // non-git repo means no federation, not an error
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return "", nil
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(repoRoot, raw)
	}
	if resolved, err := filepath.EvalSymlinks(raw); err == nil {
		raw = resolved
	}
	return filepath.Clean(raw), nil
}

// EnumerateWorktrees parses `git worktree list --porcelain` and returns one
// WorktreeInfo per linked working tree, including the main checkout.
//
// commonDir must be a valid git common dir (typically from RepoCommonDir).
// Porcelain output is identical from every worktree of the same repo.
//
// Returns (nil, nil) when git is unavailable. An empty slice means the repo
// has no linked worktrees (just the main checkout — which itself appears
// in the porcelain output for non-bare repos).
func EnumerateWorktrees(commonDir string) ([]WorktreeInfo, error) {
	if commonDir == "" {
		return nil, nil
	}
	if _, err := exec.LookPath("git"); err != nil {
		return nil, nil //nolint:nilerr // git unavailable means no worktrees, not an error
	}
	cmd := exec.Command("git", "-C", commonDir, "worktree", "list", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseWorktreePorcelain(out), nil
}

// parseWorktreePorcelain splits porcelain output into WorktreeInfo entries.
// Per `git help worktree` the format is:
//
//	worktree <path>
//	HEAD <sha>
//	branch refs/heads/<name>   OR   detached   OR   bare
//	<blank line>
//
// Optional lines may be absent; unknown keys are tolerated (porcelain is
// additive across git versions).
func parseWorktreePorcelain(out []byte) []WorktreeInfo {
	var entries []WorktreeInfo
	var cur WorktreeInfo
	flush := func() {
		if cur.Path != "" {
			entries = append(entries, cur)
		}
		cur = WorktreeInfo{}
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			path := strings.TrimPrefix(line, "worktree ")
			if resolved, err := filepath.EvalSymlinks(path); err == nil {
				path = resolved
			}
			cur.Path = filepath.Clean(path)
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "bare":
			cur.IsBare = true
		}
	}
	flush()
	return entries
}

// FindGitRoot walks up from dir to find the nearest .git directory or
// .git file (worktrees have a .git file containing "gitdir: <path>").
func FindGitRoot(dir string) (string, error) {
	d := dir
	for {
		dotGit := filepath.Join(d, ".git")
		info, err := os.Stat(dotGit)
		if err == nil {
			if info.IsDir() {
				return d, nil
			}
			// Worktree: .git is a file containing "gitdir: <path>".
			if !info.IsDir() && info.Mode().IsRegular() {
				return d, nil
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return "", fmt.Errorf("no git repository found from %s", dir)
}

func canonicalPath(path string) string {
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// parseResult holds the output of a parse worker.
type parseResult struct {
	entry    walker.FileEntry
	result   *symbols.ParseResult
	rowCount int // symbols + imports + refs for batching decisions
}

// flushBatch writes a batch of parse results to the DB in a single transaction.
// Prepares statements once for the entire batch (not per file).
// Uses SAVEPOINTs per file so a single failure doesn't corrupt the batch.
// Stats are published only after successful commit.
func flushBatch(store *Store, batch []parseResult, indexed, found, writeErrs *atomic.Int64) {
	if len(batch) == 0 {
		return
	}
	tx, err := store.db.Begin()
	if err != nil {
		writeErrs.Add(int64(len(batch)))
		return
	}

	stmts, err := PrepareBatchStmts(tx)
	if err != nil {
		tx.Rollback()
		writeErrs.Add(int64(len(batch)))
		return
	}
	defer stmts.Close()

	type fileStats struct{ symbolCount int }
	committed := make([]fileStats, 0, len(batch))

	for i, pr := range batch {
		sp := fmt.Sprintf("sp_%d", i)
		if _, err := tx.Exec("SAVEPOINT " + sp); err != nil {
			writeErrs.Add(1)
			continue
		}

		// No file hash is stored: freshness is mtime plus size.
		err := InsertFileAllStmts(stmts, pr.entry.Path, pr.entry.RelPath,
			pr.entry.Language, "", pr.entry.ModTime, pr.entry.Size,
			pr.result.Symbols, pr.result.Imports, pr.result.Refs)
		if err != nil {
			_, _ = tx.Exec("ROLLBACK TO " + sp)
			writeErrs.Add(1)
			continue
		}

		if _, err := tx.Exec("RELEASE " + sp); err != nil {
			_, _ = tx.Exec("ROLLBACK TO " + sp)
			writeErrs.Add(1)
			continue
		}

		committed = append(committed, fileStats{symbolCount: len(pr.result.Symbols)})
	}

	if err := tx.Commit(); err != nil {
		writeErrs.Add(int64(len(committed)))
	} else {
		for _, fs := range committed {
			indexed.Add(1)
			found.Add(int64(fs.symbolCount))
		}
	}
}

// Index indexes all source files under root.
// If dbPath is empty, it is auto-computed from root using RepoDBPath.
func Index(root, dbPath string, opts Options) (*Stats, error) {
	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	root = canonicalPath(root)

	// Determine the walk path: use Scope if set, otherwise root.
	walkPath := root
	if opts.Scope != "" {
		walkPath = canonicalPath(opts.Scope)
		rel, err := filepath.Rel(root, walkPath)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("scope %s is outside repo root %s", walkPath, root)
		}
		if rel == "." {
			// Scope equals the root: treat as a full unscoped index.
			opts.Scope = ""
			walkPath = root
		}
	}

	if dbPath == "" {
		var err error
		dbPath, err = RepoDBPath(root)
		if err != nil {
			return nil, fmt.Errorf("computing db path: %w", err)
		}
	}

	store, err := OpenStore(dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening store: %w", err)
	}
	defer store.Close()

	// Store repo root in metadata. A scoped run must not overwrite the
	// stored options with its run-local filter flags, so it only writes
	// metadata when the DB is brand new (repo_root absent) — that keeps
	// EnsureFresh working even if the first-ever index was scoped.
	if opts.Scope == "" {
		if err := store.SetMeta("repo_root", root); err != nil {
			return nil, fmt.Errorf("setting repo metadata: %w", err)
		}
		if err := storeIndexOptions(store, opts); err != nil {
			return nil, fmt.Errorf("setting index metadata: %w", err)
		}
	} else {
		if existing, _ := store.GetMeta("repo_root"); existing == "" {
			if err := store.SetMeta("repo_root", root); err != nil {
				return nil, fmt.Errorf("setting repo metadata: %w", err)
			}
			if err := storeIndexOptions(store, opts); err != nil {
				return nil, fmt.Errorf("setting index metadata: %w", err)
			}
		}
	}

	upgrade, err := startFormatUpgrade(store, root, opts.Scope != "")
	if err != nil {
		return nil, err
	}
	force := opts.Force || upgrade

	// RelBase keeps RelPath (and exclude matching) repo-relative even when
	// walking only a subtree. Load .cymbalignore live on every run without
	// persisting it into meta.index_exclude so edits take effect immediately.
	fileExcludes, err := LoadIgnoreFile(root)
	if err != nil {
		return nil, err
	}
	files, walkStats, err := walker.WalkWithOptions(walkPath, workers, lang.Default.Supported, walker.WalkOptions{
		Exclude:           mergeExcludes(fileExcludes, opts.Exclude),
		IncludeGenerated:  opts.IncludeGenerated,
		IncludeLargeFiles: opts.IncludeLargeFiles,
		RelBase:           root,
	})
	if err != nil {
		return nil, fmt.Errorf("walking directory: %w", err)
	}

	// Load all stored mtime_ns + size in one query for fast skip checks.
	fileChecks, err := store.AllFileChecks()
	if err != nil {
		return nil, fmt.Errorf("reading file freshness: %w", err)
	}

	// Phase 0: prune stale files (deleted/renamed since last index).
	// When scoped to a subtree, only prune files under that subtree.
	currentPaths := make(map[string]struct{}, len(files))
	for _, f := range files {
		currentPaths[f.Path] = struct{}{}
	}
	var staleRemoved int
	if opts.Scope == "" {
		staleRemoved, err = store.DeleteStalePaths(currentPaths)
	} else {
		staleRemoved, err = store.DeleteStalePathsUnder(walkPath, currentPaths)
	}

	if err != nil {
		return nil, fmt.Errorf("pruning stale files: %w", err)
	}

	// (parseResult is defined at package level)

	var (
		indexed   atomic.Int64
		unchanged atomic.Int64
		unsup     atomic.Int64
		parseErrs atomic.Int64
		found     atomic.Int64
		writeErrs atomic.Int64
	)

	totalFiles := len(files)

	parseCh := make(chan walker.FileEntry, 256)
	resultCh := make(chan parseResult, 256)

	// Phase 1: parse workers — CPU-bound, fully parallel.
	// Each worker reads the file once and parses from those bytes.
	var parseWg sync.WaitGroup
	for range workers {
		parseWg.Add(1)
		go func() {
			defer parseWg.Done()
			for f := range parseCh {
				if !lang.Default.Supported(f.Language) {
					unsup.Add(1)
					continue
				}

				if !force {
					if fc, ok := fileChecks[f.Path]; ok && fc.MtimeNs == f.ModTime.UnixNano() && fc.Size == f.Size {
						unchanged.Add(1)
						continue
					}
				}

				src, err := os.ReadFile(f.Path)
				if err != nil {
					parseErrs.Add(1)
					continue
				}

				result, err := parser.ParseBytes(src, f.Path, f.Language)
				if err != nil {
					parseErrs.Add(1)
					continue
				}

				rows := len(result.Symbols) + len(result.Imports) + len(result.Refs)
				resultCh <- parseResult{entry: f, result: result, rowCount: rows}
			}
		}()
	}

	// Close resultCh when all parsers finish.
	go func() {
		parseWg.Wait()
		close(resultCh)
	}()

	// Feed files to parse workers.
	go func() {
		for _, f := range files {
			parseCh <- f
		}
		close(parseCh)
	}()

	progressDone := startProgress(totalFiles, &indexed, &unchanged, &found)

	// Phase 2: serial writer — batched transactions, no lock contention.
	// Flush when file count >= 100 OR total rows (symbols+imports+refs) >= 50k.
	// This prevents pathological batches from symbol-dense repos.
	const (
		maxBatchFiles = 100
		maxBatchRows  = 50_000
	)
	var batch []parseResult
	batchRows := 0

	for pr := range resultCh {
		batch = append(batch, pr)
		batchRows += pr.rowCount
		if len(batch) >= maxBatchFiles || batchRows >= maxBatchRows {
			flushBatch(store, batch, &indexed, &found, &writeErrs)
			batch = batch[:0]
			batchRows = 0
		}
	}
	flushBatch(store, batch, &indexed, &found, &writeErrs)

	close(progressDone)

	pe := int(parseErrs.Load())
	we := int(writeErrs.Load())
	if err := finishFormatUpgrade(store, upgrade, opts.Scope != "", pe+we); err != nil {
		return nil, err
	}
	stats := &Stats{
		FilesIndexed:  int(indexed.Load()),
		FilesSkipped:  int(unchanged.Load()),
		FilesUnsup:    int(unsup.Load()),
		FilesExcluded: walkStats.FilesExcluded,
		BytesExcluded: walkStats.BytesExcluded,
		ParseErrors:   pe,
		WriteErrors:   we,
		SymbolsFound:  int(found.Load()),
		StaleRemoved:  staleRemoved,
		Errors:        pe + we,
	}

	return stats, nil
}

// Structure returns a structural overview of the codebase.
func Structure(dbPath string, limit int) (*StructureResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.Structure(limit)
}

// EnsureFresh performs an incremental reindex and returns the change count.
// It preserves the legacy best-effort API by returning zero on failure.
// Call EnsureFreshWithError when a query requires verified freshness.
func EnsureFresh(dbPath string) int {
	count, err := EnsureFreshWithError(dbPath)
	if err != nil {
		return 0
	}
	return count
}

// EnsureFreshWithError refreshes an index and distinguishes failures from no changes.
// An uninitialized database is indexed from the current working directory's git root.
// The returned count includes successfully refreshed files even on partial failure.
func EnsureFreshWithError(dbPath string) (int, error) {
	var (
		repoRoot string
		opts     Options
	)
	// Check existence before OpenStore so a missing DB outside a git repo fails without creating a file.
	if _, statErr := os.Stat(dbPath); !errors.Is(statErr, os.ErrNotExist) {
		store, err := OpenStore(dbPath)
		if err != nil {
			return 0, err
		}
		var rootErr, optsErr error
		repoRoot, rootErr = store.GetMeta("repo_root")
		opts, optsErr = loadIndexOptions(store)
		closeErr := store.Close()
		if err := errors.Join(rootErr, optsErr, closeErr); err != nil {
			return 0, err
		}
	}
	if repoRoot == "" {
		repoRoot = autoDetectRoot()
		if repoRoot == "" {
			return 0, fmt.Errorf("cannot locate a repository to initialize the index; run cymbal index <path>")
		}
		fmt.Fprintf(os.Stderr, "Building index for %s ...\n", repoRoot)
	}
	stats, err := Index(repoRoot, dbPath, opts)
	if err != nil {
		return 0, err
	}
	count := stats.FilesIndexed + stats.StaleRemoved
	if stats.Errors > 0 {
		return count, fmt.Errorf("incomplete index refresh: %d parse/read errors and %d write errors", stats.ParseErrors, stats.WriteErrors)
	}
	return count, nil
}

// indexFormat versions the per-symbol data the indexer stores. Bump it when a
// change must reach files that have not changed on disk, such as a new stored
// field; the next refresh then reparses every file once. Format 1 adds
// symbols.body_hash. Format 2 fixes implements edges for generic and qualified
// supertypes in Java, Kotlin, Scala, Dart and PHP. Format 3 adds static JS/TS
// re-export imports.
const indexFormat = "3"

// startFormatUpgrade reports whether the index predates indexFormat. Such an
// index lacks per-symbol data that only a reparse produces, so the run must
// reparse every file once, as if forced.
func startFormatUpgrade(store *Store, root string, scoped bool) (bool, error) {
	format, err := store.GetMeta(metaIndexFormat)
	if err != nil {
		return false, fmt.Errorf("reading index format: %w", err)
	}
	if format == indexFormat {
		return false, nil
	}
	var populated bool
	if err := store.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM files)`).Scan(&populated); err != nil {
		return false, fmt.Errorf("reading index format: %w", err)
	}
	if populated && !scoped {
		fmt.Fprintf(os.Stderr, "Rebuilding index for %s (new index format, one time) ...\n", root)
	}
	return true, nil
}

// finishFormatUpgrade records indexFormat after an upgrade run. A scoped run
// reparses only its subtree. Read, parse, or write failures can leave old rows
// in place, so only a full successful run brings the index up to date.
func finishFormatUpgrade(store *Store, upgrade, scoped bool, errorCount int) error {
	if !upgrade || scoped || errorCount > 0 {
		return nil
	}
	if err := store.SetMeta(metaIndexFormat, indexFormat); err != nil {
		return fmt.Errorf("setting index format: %w", err)
	}
	return nil
}

const (
	metaIndexFormat            = "index_format"
	metaIndexExclude           = "index_exclude"
	metaIndexIncludeGenerated  = "index_include_generated"
	metaIndexIncludeLargeFiles = "index_include_large_files"
)

func storeIndexOptions(store *Store, opts Options) error {
	exclude, err := json.Marshal(opts.Exclude)
	if err != nil {
		return err
	}
	if err := store.SetMeta(metaIndexExclude, string(exclude)); err != nil {
		return err
	}
	if err := store.SetMeta(metaIndexIncludeGenerated, strconv.FormatBool(opts.IncludeGenerated)); err != nil {
		return err
	}
	return store.SetMeta(metaIndexIncludeLargeFiles, strconv.FormatBool(opts.IncludeLargeFiles))
}

func loadIndexOptions(store *Store) (Options, error) {
	var opts Options
	raw, err := store.GetMeta(metaIndexExclude)
	if err != nil {
		return opts, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &opts.Exclude); err != nil {
			return opts, fmt.Errorf("reading index exclusions: %w", err)
		}
	}
	opts.IncludeGenerated, err = loadIndexBool(store, metaIndexIncludeGenerated)
	if err != nil {
		return opts, err
	}
	opts.IncludeLargeFiles, err = loadIndexBool(store, metaIndexIncludeLargeFiles)
	return opts, err
}

func loadIndexBool(store *Store, key string) (bool, error) {
	raw, err := store.GetMeta(key)
	if err != nil || raw == "" {
		return false, err
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", key, err)
	}
	return value, nil
}

// autoDetectRoot resolves the git root from cwd for auto-indexing.
func autoDetectRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	root, err := FindGitRoot(cwd)
	if err != nil {
		return ""
	}
	return canonicalPath(root)
}

// startProgress launches a goroutine that prints indexing progress to stderr.
// It only activates after 10s to avoid flicker on small repos.
// Close the returned channel to stop it.
func startProgress(total int, indexed, skipped, found *atomic.Int64) chan struct{} {
	done := make(chan struct{})
	go func() {
		select {
		case <-time.After(10 * time.Second):
		case <-done:
			return
		}
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				n := indexed.Load() + skipped.Load()
				pct := float64(n) / float64(total) * 100
				fmt.Fprintf(os.Stderr, "\r  [%d/%d] %.1f%% — %d symbols found",
					n, total, pct, found.Load())
			case <-done:
				fmt.Fprintf(os.Stderr, "\r%80s\r", "")
				return
			}
		}
	}()
	return done
}

// readLines reads lines startLine..endLine from a file.
func readLines(path string, startLine, endLine int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	var b strings.Builder
	scanner := newLargeLineScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		if lineNum < startLine {
			continue
		}
		if lineNum > endLine {
			break
		}
		b.WriteString(scanner.Text())
		b.WriteByte('\n')
	}
	return b.String()
}

// Repo holds info about an indexed repo (used for listing all repos).
type Repo struct {
	Path        string `json:"path"`
	FileCount   int    `json:"file_count"`
	SymbolCount int    `json:"symbol_count"`
	DBPath      string `json:"db_path"`
}

// ListRepos scans the active cymbal cache directory for indexed repositories.
func ListRepos() ([]Repo, error) {
	base, err := cymbalDir()
	if err != nil {
		return nil, err
	}
	pattern := filepath.Join(base, "repos", "*", "index.db")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}

	var repos []Repo
	for _, dbPath := range matches {
		store, err := OpenStore(dbPath)
		if err != nil {
			continue
		}
		stats, err := store.RepoStats()
		store.Close()
		if err != nil || stats.Path == "" {
			continue
		}
		repos = append(repos, Repo{
			Path:        stats.Path,
			FileCount:   stats.FileCount,
			SymbolCount: stats.SymbolCount,
			DBPath:      dbPath,
		})
	}
	return repos, nil
}

// FileOutline returns symbols for a file.
func FileOutline(dbPath, filePath string) ([]SymbolResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	filePath = canonicalPath(filePath)
	return store.FileSymbols(filePath)
}

// SearchSymbols searches across all indexed repos.
func SearchSymbols(dbPath string, q SearchQuery) ([]SymbolResult, error) {
	if q.Limit <= 0 {
		q.Limit = 50
	}
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.searchSymbols(q.Text, q.Kind, q.Language, q.Exact, q.IgnoreCase, q.Limit, q.Paths)
}

// ListFileNames returns the repo-relative paths of indexed files, sorted,
// optionally filtered by exact language name and by a pathmatch pattern
// (same semantics as the CLI --path/--exclude filters: substring for plain
// strings, glob with ** support otherwise). The result reflects the current
// index contents: files skipped by walk rules or exclusions are absent.
func ListFileNames(dbPath, language, pattern string) ([]string, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	files, err := store.AllFiles(language)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		if pattern != "" && !pathmatch.MatchAny(f.RelPath, []string{pattern}) {
			continue
		}
		names = append(names, f.RelPath)
	}
	return names, nil
}

// RepoStats returns overview statistics for the repo in the given database.
func RepoStats(dbPath string) (*RepoStatsResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.RepoStats()
}

func newLargeLineScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	return scanner
}

// FindReferences finds files that reference a symbol name.
func FindReferences(dbPath, name string, limit int) ([]RefResult, error) {
	return FindReferencesWithPaths(dbPath, name, limit, PathFilter{})
}

// FindReferencesWithPaths applies path constraints before the result limit.
func FindReferencesWithPaths(dbPath, name string, limit int, paths PathFilter) ([]RefResult, error) {
	if limit <= 0 {
		limit = 50
	}
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.findReferences(name, nil, limit, paths)
}

// FindImporters finds files that import the file containing a symbol.
func FindImporters(dbPath, symbolName string, depth, limit int) ([]ImporterResult, error) {
	if limit <= 0 {
		limit = 50
	}
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.FindImporters(symbolName, depth, limit)
}

// FindImportersByPath finds files that import a given file or package path directly.
func FindImportersByPath(dbPath, target string, depth, limit int) ([]ImporterResult, error) {
	if limit <= 0 {
		limit = 50
	}
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.FindImportersByPath(target, depth, limit)
}

// FindImplementors finds local types that declare themselves as implementing /
// conforming to / extending the given target name.
func FindImplementors(dbPath, target string, limit int) ([]ImplementorResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.FindImplementors(target, limit)
}

// FindImplements returns the inheritance / conformance edges declared by a
// specific local type (the inverse of FindImplementors).
func FindImplements(dbPath, typeName string, limit int) ([]ImplementorResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.FindImplements(typeName, limit)
}

// ContextResult bundles all context needed to understand a symbol.
type ContextResult struct {
	Symbol       SymbolResult        `json:"symbol"`
	Source       string              `json:"source"`
	TypeRefs     []SymbolResult      `json:"type_refs"`
	Callers      []RefResult         `json:"callers"`
	FileImports  []string            `json:"file_imports"`
	Implementors []ImplementorResult `json:"implementors,omitempty"`
	Implements   []ImplementorResult `json:"implements,omitempty"`
	Matches      []SymbolResult      `json:"matches,omitempty"`
	MatchCount   int                 `json:"match_count,omitempty"`
	Ambiguous    bool                `json:"ambiguous,omitempty"`
}

// SymbolContext returns bundled context for a symbol: source, type refs, callers, and file imports.
func SymbolContext(dbPath, symbolName string, callerLimit int) (*ContextResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}

	// Resolve symbol by exact name.
	results, err := store.SearchSymbols(symbolName, "", "", true, false, 100)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("symbol not found: %s", symbolName)
	}
	if len(results) > 1 {
		RankSymbols(results)
	}

	sym := results[0]
	altMatches := append([]SymbolResult(nil), results...)

	// Read source from file.
	source := readLines(sym.File, sym.StartLine, sym.EndLine)

	// Find type-like symbols referenced in the symbol's range.
	typeRefs, err := store.TypeRefsInRange(sym.File, sym.StartLine, sym.EndLine)
	if err != nil {
		return nil, err
	}

	// Find callers.
	callers, err := store.FindReferences(sym.Name, callerLimit)
	if err != nil {
		return nil, err
	}

	// Get file imports.
	imports, err := store.FileImports(sym.File)
	if err != nil {
		return nil, err
	}

	// Inheritance / conformance edges for type-like symbols. Best-effort; empty
	// for functions and modules.
	var implementors, implements []ImplementorResult
	switch sym.Kind {
	case "class", "struct", "type", "interface", "trait", "enum",
		"object", "mixin", "extension", "protocol", "record", "actor":
		implementors, _ = store.FindImplementors(sym.Name, 20)
		implements, _ = store.FindImplements(sym.Name, 20)
	}

	return &ContextResult{
		Symbol:       sym,
		Source:       source,
		TypeRefs:     typeRefs,
		Callers:      callers,
		FileImports:  imports,
		Implementors: implementors,
		Implements:   implements,
		Matches:      altMatches,
		MatchCount:   len(altMatches),
		Ambiguous:    len(altMatches) > 1,
	}, nil
}

// AmbiguousError is returned when a symbol name matches multiple symbols.
type AmbiguousError struct {
	Name    string
	Matches []SymbolResult
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("multiple matches for '%s'", e.Name)
}

// InvestigateResult is a kind-adaptive response that returns
// the right shape of information based on what the symbol is.
type InvestigateResult struct {
	Symbol       SymbolResult        `json:"symbol"`
	Source       string              `json:"source"`
	Kind         string              `json:"investigate_kind"`       // "function", "type", "module"
	Refs         []RefResult         `json:"refs,omitempty"`         // callers/usages (functions)
	Impact       []ImpactResult      `json:"impact,omitempty"`       // transitive callers (functions)
	Members      []SymbolResult      `json:"members,omitempty"`      // methods/fields (types)
	Outline      []SymbolResult      `json:"outline,omitempty"`      // file overview (when symbol is a file-level type)
	Implementors []ImplementorResult `json:"implementors,omitempty"` // types that implement/conform to this (for interface/protocol/trait kinds)
	Implements   []ImplementorResult `json:"implements,omitempty"`   // what this type implements/extends (for class-like kinds)
}

// InvestigateOpts controls symbol resolution for Investigate.
type InvestigateOpts struct {
	FileHint string // filter matches to symbols in this file path (substring match)
	// Scope controls cross-language resolution for the refs/impact sections.
	// Empty defaults to ResolveScopeFamily (see NormalizeScope).
	Scope ResolveScope
}

// Investigate returns kind-adaptive context for a symbol.
// The symbol's kind (from the index) drives which data is included:
//   - function/method: source + refs + shallow impact
//   - class/struct/type/interface: source + members + importers-as-refs
//   - ambiguous: returns AmbiguousError with ranked candidates
//
// The source is returned in full, even for a large type.
func Investigate(dbPath, symbolName string, opts ...InvestigateOpts) (*InvestigateResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}

	results, err := store.SearchSymbols(symbolName, "", "", true, false, 100)
	if err != nil {
		return nil, err
	}

	var o InvestigateOpts
	if len(opts) > 0 {
		o = opts[0]
	}

	// Apply file hint filter if provided.
	if o.FileHint != "" {
		var filtered []SymbolResult
		for _, r := range results {
			if strings.HasSuffix(r.RelPath, o.FileHint) || strings.Contains(r.RelPath, o.FileHint) {
				filtered = append(filtered, r)
			}
		}
		if len(filtered) > 0 {
			results = filtered
		}
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("symbol not found: %s", symbolName)
	}
	if len(results) > 1 {
		return nil, &AmbiguousError{Name: symbolName, Matches: results}
	}
	return investigate(store, results[0], o.Scope, 0), nil
}

// InvestigateResolved builds an InvestigateResult for a pre-resolved symbol.
// Use when the caller already resolved the symbol (e.g., via flexResolve).
// A type's source is capped at maxTypeSourceLines, since its members are
// listed separately.
func InvestigateResolved(dbPath string, sym SymbolResult, opts ...InvestigateOpts) (*InvestigateResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	var o InvestigateOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return investigate(store, sym, o.Scope, maxTypeSourceLines), nil
}

// maxTypeSourceLines is how much of a type's source InvestigateResolved keeps.
const maxTypeSourceLines = 60

// investigateTypeKinds are the kinds investigated as types: members, references
// and inheritance edges, with the source cap applied.
var investigateTypeKinds = map[string]bool{
	"class": true, "struct": true, "type": true, "interface": true,
	"trait": true, "enum": true, "object": true, "mixin": true,
	"extension": true, "protocol": true, "record": true, "actor": true,
}

// investigate builds the kind-adaptive result for sym. typeSourceCap limits a
// type's source to that many lines; 0 keeps all of it.
func investigate(store *Store, sym SymbolResult, scope ResolveScope, typeSourceCap int) *InvestigateResult {
	isType := investigateTypeKinds[sym.Kind]
	srcEnd := sym.EndLine
	if isType && typeSourceCap > 0 && srcEnd-sym.StartLine+1 > typeSourceCap {
		srcEnd = sym.StartLine + typeSourceCap - 1
	}
	source := readLines(sym.File, sym.StartLine, srcEnd)
	if srcEnd < sym.EndLine {
		source += fmt.Sprintf("\n... (%d more lines — see cymbal show %s:%d-%d)\n",
			sym.EndLine-srcEnd, sym.RelPath, sym.StartLine, sym.EndLine)
	}

	langs := scopeLanguages(sym.Language, scope)
	res := &InvestigateResult{
		Symbol: sym,
		Source: source,
	}

	switch {
	case sym.Kind == "function" || sym.Kind == "method":
		res.Kind = "function"
		res.Refs, _ = store.FindReferencesInLangs(sym.Name, langs, 20)
		res.Impact, _ = store.FindImpactInLangs(sym.Name, langs, 2, 20)

	case isType:
		res.Kind = "type"
		res.Members, _ = store.ChildSymbols(sym.Name, 50, sym.File)
		// For types, show who references the type name.
		res.Refs, _ = store.FindReferencesInLangs(sym.Name, langs, 20)
		// Inheritance / conformance edges (both directions, best-effort).
		res.Implementors, _ = store.FindImplementors(sym.Name, 20)
		res.Implements, _ = store.FindImplements(sym.Name, 20)

	default:
		// Unknown kind — return source + refs as best effort.
		res.Kind = sym.Kind
		res.Refs, _ = store.FindReferencesInLangs(sym.Name, langs, 20)
	}
	return res
}

// SymbolLanguages returns the distinct languages of indexed symbols with the
// given name. Empty when the name isn't indexed. Used to detect a seed name
// that spans multiple languages (an ambiguous starting point).
func SymbolLanguages(dbPath, name string) ([]string, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.SymbolLanguages(name)
}

// FindImpact performs transitive caller analysis for a symbol, unrestricted by
// language.
func FindImpact(dbPath, symbolName string, depth, limit int) ([]ImpactResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.FindImpact(symbolName, depth, limit)
}

// FindImpactWithScope is FindImpact constrained to a resolution scope. It
// derives the scope from the seed symbol's indexed language(s): callers are
// followed only through refs in those languages (family-expanded by default).
// A seed spanning multiple languages uses the union of their families. With
// ResolveScopeAll, or when the seed has no indexed language to scope from, it
// is unrestricted.
//
// noTests drops test-file callers during traversal. The returned bool reports
// whether the per-symbol limit truncated the result set.
func FindImpactWithScope(dbPath, symbolName string, scope ResolveScope, depth, limit int, noTests bool) ([]ImpactResult, bool, error) {
	return FindImpactWithOptions(dbPath, symbolName, ImpactOptions{
		Scope: scope, Depth: depth, Limit: limit, NoTests: noTests,
	})
}

// ImpactOptions controls FindImpactWithOptions (mirroring TraceOptions).
type ImpactOptions struct {
	// Scope is the cross-language resolution scope (family-expanded default).
	Scope ResolveScope
	// Depth and Limit bound the BFS; both are clamped (see ClampImpactBounds).
	Depth, Limit int
	// NoTests hides test-file callers (hide-but-traverse: their own callers
	// are still explored).
	NoTests bool
	// TestPaths are user-supplied --test-path patterns layered over the
	// built-in test conventions (see NewClassifier).
	TestPaths []string
}

// FindImpactWithOptions is FindImpactWithScope with explicit control over
// test-caller classification. The returned bool reports whether the
// per-symbol limit truncated the result set.
func FindImpactWithOptions(dbPath, symbolName string, opts ImpactOptions) ([]ImpactResult, bool, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, false, err
	}
	var langs []string
	if NormalizeScope(opts.Scope) != ResolveScopeAll {
		if seedLangs, err := store.SymbolLanguages(symbolName); err == nil {
			langs = scopeLanguagesUnion(seedLangs, opts.Scope)
		}
	}
	return store.findImpactInLangs(symbolName, langs, opts.Depth, opts.Limit, opts.NoTests, NewClassifier(opts.TestPaths))
}

// FindTrace performs downward call graph traversal for a symbol.
// kinds filters which ref kinds count as edges (default: {"call"}).
func FindTrace(dbPath, symbolName string, depth, limit int, kinds ...string) ([]TraceResult, error) {
	return FindTraceWithOptions(dbPath, symbolName, depth, limit, TraceOptions{}, kinds...)
}

// FindTraceWithOptions is FindTrace with explicit control over filtering.
func FindTraceWithOptions(dbPath, symbolName string, depth, limit int, opts TraceOptions, kinds ...string) ([]TraceResult, error) {
	rows, _, err := FindTraceWithTruncation(dbPath, symbolName, depth, limit, opts, kinds...)
	return rows, err
}

// FindTraceWithTruncation is FindTraceWithOptions that also reports whether the
// per-query limit truncated the result set (detected by over-fetching one row).
func FindTraceWithTruncation(dbPath, symbolName string, depth, limit int, opts TraceOptions, kinds ...string) ([]TraceResult, bool, error) {
	if limit <= 0 {
		limit = 50
	}
	store, err := openCached(dbPath)
	if err != nil {
		return nil, false, err
	}
	return store.findTraceWithOptions(symbolName, depth, limit, opts, kinds...)
}

// BuildGraph renders symbol relationships as a graph from an opened DB.
// Direction is up | down | both; see GraphQuery for full options.
func BuildGraph(dbPath string, q GraphQuery) (*GraphResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.BuildGraph(q)
}

// SearchSymbolsFlex performs a flexible search: case-insensitive + prefix match.
// Used as a fallback when exact name match returns no results.
func SearchSymbolsFlex(dbPath, name string, limit int) ([]SymbolResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}

	// Try case-insensitive exact match first.
	results, err := store.SearchSymbolsCI(name, limit)
	if err != nil {
		return nil, err
	}
	if len(results) > 0 {
		return results, nil
	}

	// Fall back to FTS prefix match.
	return store.SearchSymbols(name, "", "", false, false, limit)
}

// SymbolsByName finds symbols by exact name (for show command).
// RepoRootFromDB returns the repo root stored in an existing DB, or "" on failure.
// Stat first so probing an unindexed path never creates an empty SQLite file.
func RepoRootFromDB(dbPath string) string {
	if dbPath == "" {
		return ""
	}
	if info, err := os.Stat(dbPath); err != nil || info.IsDir() {
		return ""
	}
	store, err := openCached(dbPath)
	if err != nil {
		return ""
	}
	root, _ := store.GetMeta("repo_root")
	return root
}

func SymbolsByName(dbPath, name string) ([]SymbolResult, error) {
	store, err := openCached(dbPath)
	if err != nil {
		return nil, err
	}
	return store.SearchSymbols(name, "", "", true, false, 100)
}
