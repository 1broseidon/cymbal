package cmd

import (
	"strings"
	"testing"
)

func FuzzSplitShellish(f *testing.F) {
	seeds := []string{
		`rg "foo bar" cmd/`,
		`grep -n 'hello world' file.go | head -n 5`,
		`git grep -e "unterminated`,
		`rg foo; rm -rf /`,
		`rg a&&b`,
		``,
		`   	  `,
		`'' ""`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fields := splitShellish(s)
		for _, tok := range fields {
			if tok == "" {
				t.Fatalf("splitShellish(%q) produced empty token", s)
			}
		}
		quoted := shQuoteIfNeeded(s)
		if quoted == "" {
			t.Fatalf("shQuoteIfNeeded(%q) returned empty string", s)
		}
		// Strings with spaces or quotes must be wrapped in single quotes.
		if strings.ContainsAny(s, " \t'\"|;&$") && (!strings.HasPrefix(quoted, "'") || !strings.HasSuffix(quoted, "'")) {
			t.Fatalf("shQuoteIfNeeded(%q) = %q, expected single-quoted output", s, quoted)
		}
	})
}

func FuzzDiffAndTargetParsers(f *testing.F) {
	f.Add("diff --git a/foo.go b/foo.go\n--- a/foo.go\n+++ b/foo.go\n@@ -1,2 +1,3 @@\n line1\n+added\n-removed\n", 1, 10)
	f.Add("diff --cc conflict.go\n@@@ -1,2 -1,2 +1,3 @@@\n++conflict\n", 1, 5)
	f.Add("cmd/show.go:L10-L25", 10, 25)
	f.Add("cmd/show.go:Foo", 0, 0)
	f.Add("@@ -0,0 +1,5 @@", 1, 5)
	f.Add("@@ -bad +bad @@", -1, -1)
	f.Add("", 0, 0)

	f.Fuzz(func(t *testing.T, input string, startLine, endLine int) {
		files := parseChangedFiles(input)
		for _, cf := range files {
			for ln := range cf.OldLines {
				if ln <= 0 {
					t.Fatalf("parseChangedFiles recorded non-positive OldLine %d", ln)
				}
			}
			for ln := range cf.NewLines {
				if ln <= 0 {
					t.Fatalf("parseChangedFiles recorded non-positive NewLine %d", ln)
				}
			}
		}

		_, _, _ = parseHunkStarts(input)
		_, _ = parseHunkHeader(input)
		_ = filterDiffHunks(input, startLine, endLine)
		_, _, _ = parseFileTarget(input)
		_, sym := parseSymbolArg(input)
		if input != "" && sym == "" {
			t.Fatalf("parseSymbolArg(%q) returned empty symbol", input)
		}
	})
}
