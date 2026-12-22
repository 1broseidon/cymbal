package index

import "testing"

// complete needs symbol evidence for every analyzed definition and a
// bench-validated language. These fixtures use hunk seeds through the real
// parser and index.

func TestAffectedTestsCompleteNeedsValidatedLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, source, seed string
		files              map[string]string
	}{
		{"rust inline test", "src/lib.rs", "add", map[string]string{
			"src/lib.rs": "pub fn add(a: i32, b: i32) -> i32 {\n    a + b\n}\n\n#[cfg(test)]\nmod tests {\n    use super::*;\n\n    #[test]\n    fn adds() {\n        assert_eq!(add(1, 2), 3);\n    }\n}\n",
		}},
		{"c data-driven test", "src/eval.c", "jq_next", map[string]string{
			"src/eval.c":    "int jq_next(int state) {\n    return state + 1;\n}\n",
			"tests/jq.test": ".a\n{\"a\":1}\n1\n",
		}},
		{"ember glimmer component", "app/components/card.gts", "Card", map[string]string{
			"app/components/card.gts":        "export class Card {\n  <template>hi</template>\n}\n",
			"tests/components/card.test.gts": "import { Card } from '../../app/components/card';\ntest('renders', () => { new Card(); });\n",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAffectedFixture(t, tc.files)
			r := selectAffected(t, f, AffectedTestsInput{Symbols: []AffectedTestSymbol{f.seed(t, tc.source, tc.seed)}}, AffectedTestsOptions{})
			assertAffectedGap(t, r, "unvalidated_language")
			for _, l := range r.Limitations {
				if l.Code == "unvalidated_language" && l.Path != tc.source {
					t.Fatalf("language gap names the wrong path: %+v", l)
				}
			}
		})
	}
}

func TestAffectedTestsSeedWithoutTestEvidenceIsPartial(t *testing.T) {
	f := newAffectedFixture(t, map[string]string{
		"source.go":           "package p\nfunc alpha() {}\nfunc beta() {}\n",
		"tests/alpha_test.go": "package p\nfunc TestAlpha() { alpha() }\n",
	})
	alpha, beta := f.seed(t, "source.go", "alpha"), f.seed(t, "source.go", "beta")
	for _, tc := range []struct {
		name  string
		seeds []AffectedTestSymbol
		want  []string
	}{
		{"only untested seed", []AffectedTestSymbol{beta}, nil},
		{"tested and untested seeds", []AffectedTestSymbol{alpha, beta}, []string{"tests/alpha_test.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := selectAffected(t, f, AffectedTestsInput{Symbols: tc.seeds}, AffectedTestsOptions{})
			assertAffectedPaths(t, r, tc.want...)
			assertAffectedGap(t, r, "no_test_evidence")
			for _, l := range r.Limitations {
				if l.Code != "no_test_evidence" || l.Seed == nil || l.Seed.Name != "beta" || l.Path != "source.go" {
					t.Fatalf("only beta lacks test evidence: %+v", r.Limitations)
				}
			}
			if len(tc.want) > 0 && r.Tests[0].Confidence != "high" {
				t.Fatalf("found test lost its ranking: %+v", r.Tests[0])
			}
		})
	}
}

func TestAffectedTestsValidatedLanguageWithDirectTestIsComplete(t *testing.T) {
	// Test files avoid colocated names and imports: those record heuristic gaps.
	for _, tc := range []struct {
		name, source, seed, test string
		files                    map[string]string
	}{
		{"go", "calc.go", "Add", "add_test.go", map[string]string{
			"calc.go":     "package calc\n\nfunc Add(a, b int) int { return a + b }\n",
			"add_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n",
		}},
		{"typescript", "src/sum.ts", "sum", "tests/sum.test.ts", map[string]string{
			"src/sum.ts":        "export function sum(a: number, b: number): number {\n  return a + b;\n}\n",
			"tests/sum.test.ts": "test('sum', () => {\n  expect(sum(1, 2)).toBe(3);\n});\n",
		}},
		{"python", "pkg/calc.py", "add", "tests/test_calc.py", map[string]string{
			"pkg/calc.py":        "def add(a, b):\n    return a + b\n",
			"tests/test_calc.py": "def test_add():\n    assert add(1, 2) == 3\n",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAffectedFixture(t, tc.files)
			r := selectAffected(t, f, AffectedTestsInput{Symbols: []AffectedTestSymbol{f.seed(t, tc.source, tc.seed)}}, AffectedTestsOptions{})
			assertAffectedPaths(t, r, tc.test)
			affectedEvidence(t, r.Tests[0], "direct_reference")
			if r.Status != "complete" || r.Fallback.Recommended || len(r.Limitations) != 0 {
				t.Fatalf("validated language with direct test: %+v", r)
			}
		})
	}
}

// The index records calls, composite literals, and type uses, but not reads of
// constants or variables. These fixtures follow the PR #103 maintainer case:
// changing Max breaks TestCap, which reads Max only through Cap.
func TestAffectedTestsChangedValueIsPartial(t *testing.T) {
	source := "package consts\n\nconst Max = 10\n\nvar Limit = 5\n\nfunc Cap(n int) int {\n\tif n > Max {\n\t\treturn Max\n\t}\n\treturn n\n}\n"
	capTest := "package consts\n\nimport \"testing\"\n\nfunc TestCap(t *testing.T) {\n\tif Cap(50) != 10 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
	// math.Max is a call to another symbol named Max. It must not prove complete.
	decoy := "package other\n\nimport (\n\t\"math\"\n\t\"testing\"\n)\n\nfunc TestBig(t *testing.T) { _ = math.Max(1, 2) }\n"
	for _, tc := range []struct {
		name, seed string
		extra      map[string]string
		want       []string
	}{
		{"constant without recorded reads", "Max", nil, nil},
		{"variable without recorded reads", "Limit", nil, nil},
		{"constant name called in unrelated test", "Max", map[string]string{"other/o_test.go": decoy}, []string{"other/o_test.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"consts/c.go": source, "consts/cap_test.go": capTest}
			for p, content := range tc.extra {
				files[p] = content
			}
			f := newAffectedFixture(t, files)
			r := selectAffected(t, f, AffectedTestsInput{Symbols: []AffectedTestSymbol{f.seed(t, "consts/c.go", tc.seed)}}, AffectedTestsOptions{})
			assertAffectedPaths(t, r, tc.want...)
			assertAffectedGap(t, r, "untracked_value_reads")
			for _, l := range r.Limitations {
				if l.Code == "untracked_value_reads" && (l.Path != "consts/c.go" || l.Seed == nil || l.Seed.Name != tc.seed) {
					t.Fatalf("value gap names the wrong definition: %+v", l)
				}
			}
		})
	}
}
