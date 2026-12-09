package pathmatch

import (
	"strings"
	"testing"
)

func FuzzMatchGlob(f *testing.F) {
	seeds := [][2]string{
		{"**/*.go", "cmd/show.go"},
		{"cmd/*.go", "cmd/show.go"},
		{"**/internal/**", "a/b/internal/c/d.go"},
		{"a/**/b/**/c", "a/x/b/y/c"},
		{"[unclosed", "a/b.go"},
		{"**/**/**", "x"},
		{"./cmd/show.go", "cmd/show.go"},
		{"a\\b\\*.go", "a/b/c.go"},
		{"", ""},
		{"*", "a"},
		{"*/*", "a/b/c"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, glob, rel string) {
		// Cap segment counts so adversarial "**/**/**..." inputs stay fast
		// during fuzzing while still exercising deep recursive patterns.
		if strings.Count(glob, "/") > 12 || strings.Count(rel, "/") > 12 {
			return
		}
		got := MatchGlob(glob, rel)
		// Leading "./" normalization must be transparent on both arguments.
		if !strings.HasPrefix(glob, "./") && !strings.HasPrefix(rel, "./") {
			if got2 := MatchGlob("./"+glob, "./"+rel); got != got2 {
				// Only differs if glob/rel started with "/" (Normalize doesn't strip leading slash).
				if !strings.HasPrefix(glob, "/") && !strings.HasPrefix(rel, "/") {
					t.Fatalf("leading ./ changed MatchGlob(%q, %q): %v vs %v", glob, rel, got, got2)
				}
			}
		}
		_ = MatchAny(rel, []string{glob})
	})
}

func TestPathmatchProperties(t *testing.T) {
	cases := []string{
		"cmd/show.go",
		"./cmd/show.go",
		"index/store.go",
		"a/b/c.txt",
		"README.md",
	}

	for _, rel := range cases {
		norm := Normalize(rel)
		// Single-prefix Normalize is idempotent on ordinary relative paths.
		if got := Normalize(norm); got != norm {
			t.Errorf("Normalize(%q) not idempotent: %q -> %q", rel, norm, got)
		}
		// Exact non-glob path matches itself under MatchGlob and MatchAny.
		if !MatchGlob(norm, rel) {
			t.Errorf("MatchGlob(%q, %q) = false, want true", norm, rel)
		}
		if !MatchAny(rel, []string{norm}) {
			t.Errorf("MatchAny(%q, [%q]) = false, want true", rel, norm)
		}
		// "**" matches any path.
		if !MatchGlob("**", rel) {
			t.Errorf("MatchGlob(** , %q) = false, want true", rel)
		}
		// MatchAny is monotone when adding extra patterns.
		if MatchAny(rel, []string{"*.go"}) && !MatchAny(rel, []string{"*.rs", "*.go", "docs/**"}) {
			t.Errorf("MatchAny lost match when adding patterns for %q", rel)
		}
	}

	// Empty/whitespace patterns never match anything.
	if MatchAny("cmd/show.go", []string{"", "   ", "\t"}) {
		t.Error("MatchAny matched whitespace-only patterns")
	}
	// Malformed glob syntax returns false rather than panicking.
	if MatchGlob("[abc", "a") {
		t.Error("MatchGlob matched malformed character class")
	}
}
