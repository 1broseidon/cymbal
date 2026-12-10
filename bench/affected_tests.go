package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// AffectedTestsCase applies one exact edit to a pinned corpus file and checks
// `cymbal affected-tests` against the tests that really cover the edit.
type AffectedTestsCase struct {
	Name       string   `yaml:"name"`
	File       string   `yaml:"file"`
	Find       string   `yaml:"find"`
	Replace    string   `yaml:"replace"`
	KnownTests []string `yaml:"known_tests"`
	MustSelect []string `yaml:"must_select"`
}

type AffectedTestsResult struct {
	Repo         string
	Name         string
	Status       string
	Selected     []string
	KnownFound   int
	KnownTotal   int
	MissedKnown  []string
	MissedSelect []string
	Passed       bool
	Details      string
}

func benchAffectedTests(cymbalBin string, repos []Repo, corpusDir string) []AffectedTestsResult {
	var results []AffectedTestsResult
	for _, repo := range repos {
		dir := filepath.Join(corpusDir, repo.Name)
		for _, c := range repo.AffectedTests {
			r := runAffectedTestsCase(cymbalBin, dir, c)
			r.Repo = repo.Name
			results = append(results, r)
		}
	}
	return results
}

// runAffectedTestsCase restores the corpus file with git even when the edit or
// the command fails, so later phases and cases see the pinned tree.
func runAffectedTestsCase(cymbalBin, dir string, c AffectedTestsCase) (r AffectedTestsResult) {
	r = AffectedTestsResult{Name: c.Name, KnownTotal: len(c.KnownTests)}
	path := filepath.Join(dir, filepath.FromSlash(c.File))
	src, err := os.ReadFile(path)
	if err != nil {
		r.Details = err.Error()
		return r
	}
	if n := strings.Count(string(src), c.Find); n != 1 {
		r.Details = fmt.Sprintf("find text matches %d times in %s, want 1", n, c.File)
		return r
	}
	defer func() {
		restore := exec.Command("git", "checkout", "--", c.File)
		restore.Dir = dir
		if out, err := restore.CombinedOutput(); err != nil {
			r.Passed = false
			r.Details = appendDetail(r.Details, fmt.Sprintf("restore %s: %v: %s", c.File, err, strings.TrimSpace(string(out))))
		}
	}()
	if err := os.WriteFile(path, []byte(strings.Replace(string(src), c.Find, c.Replace, 1)), 0o644); err != nil {
		r.Details = err.Error()
		return r
	}
	cmd := exec.Command(cymbalBin, "affected-tests", "--json")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		r.Details = fmt.Sprintf("affected-tests: %v: %s", err, strings.TrimSpace(stderr.String()))
		return r
	}
	var payload struct {
		Results struct {
			Status string `json:"status"`
			Tests  []struct {
				Path string `json:"path"`
			} `json:"tests"`
		} `json:"results"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		r.Details = fmt.Sprintf("parse affected-tests json: %v", err)
		return r
	}
	r.Status = payload.Results.Status
	selected := map[string]bool{}
	for _, t := range payload.Results.Tests {
		r.Selected = append(r.Selected, t.Path)
		selected[t.Path] = true
	}
	for _, p := range c.KnownTests {
		if selected[p] {
			r.KnownFound++
		} else {
			r.MissedKnown = append(r.MissedKnown, p)
		}
	}
	for _, p := range c.MustSelect {
		if !selected[p] {
			r.MissedSelect = append(r.MissedSelect, p)
		}
	}
	r.Passed = true
	if len(r.MissedKnown) > 0 && r.Status == "complete" {
		r.Passed = false
		r.Details = appendDetail(r.Details, "status complete but known tests missed: "+strings.Join(r.MissedKnown, ", "))
	}
	if len(r.MissedSelect) > 0 {
		r.Passed = false
		r.Details = appendDetail(r.Details, "must_select missing: "+strings.Join(r.MissedSelect, ", "))
	}
	return r
}

func affectedTestsFailures(results []AffectedTestsResult) int {
	n := 0
	for _, r := range results {
		if !r.Passed {
			n++
		}
	}
	return n
}

func runPhase8AffectedTests(cymbalBin string, repos []Repo, corpusDir string) []AffectedTestsResult {
	fmt.Println("\n=== Phase 8: Affected Tests ===")
	results := benchAffectedTests(cymbalBin, repos, corpusDir)
	for _, r := range results {
		mark := "✓"
		if !r.Passed {
			mark = "✗"
		}
		fmt.Printf("  %s %s/%s | status=%s selected=%d known=%d/%d\n", mark, r.Repo, r.Name, r.Status, len(r.Selected), r.KnownFound, r.KnownTotal)
		for _, p := range r.Selected {
			fmt.Printf("      %s\n", p)
		}
		if r.Details != "" {
			fmt.Printf("    %s\n", r.Details)
		}
	}
	if len(results) > 0 {
		passed := len(results) - affectedTestsFailures(results)
		fmt.Printf("\n  Affected tests: %d/%d cases passed\n", passed, len(results))
	}
	return results
}

func writeAffectedTestsSection(b *strings.Builder, results []AffectedTestsResult) {
	b.WriteString("## Affected Tests\n\n")
	b.WriteString("A case fails when `status` is `complete` and a known covering test is not selected, or when a `must_select` test is not selected.\n\n")
	b.WriteString("| Repo | Case | Status | Selected | Known-test recall | Top selected | Result |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")
	if len(results) == 0 {
		b.WriteString("| — | — | — | — | — | — | No affected-tests cases configured |\n\n")
		return
	}
	for _, r := range results {
		mark := "✓"
		if !r.Passed {
			mark = "✗ " + r.Details
		}
		top := r.Selected
		more := ""
		if len(top) > 3 {
			more = fmt.Sprintf(" (+%d more)", len(top)-3)
			top = top[:3]
		}
		shown := "—"
		if len(top) > 0 {
			shown = "`" + strings.Join(top, "`, `") + "`" + more
		}
		fmt.Fprintf(b, "| %s | `%s` | %s | %d | %d/%d | %s | %s |\n", r.Repo, r.Name, r.Status, len(r.Selected), r.KnownFound, r.KnownTotal, shown, mark)
	}
	passed := len(results) - affectedTestsFailures(results)
	fmt.Fprintf(b, "\n**Overall: %d/%d (%.0f%%)**\n\n", passed, len(results), pct(passed, len(results)))
}
