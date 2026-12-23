package index

import (
	"fmt"
	"testing"
	"time"

	"github.com/1broseidon/cymbal/symbols"
)

func addStructureFile(t *testing.T, s *Store, relPath, lang string, imports []string) int64 {
	t.Helper()
	id, err := s.UpsertFile("/repo/"+relPath, relPath, lang, "hash", time.Now(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(imports) > 0 {
		imps := make([]symbols.Import, len(imports))
		for i, raw := range imports {
			imps[i] = symbols.Import{RawPath: raw, Language: lang}
		}
		if err := s.InsertImports(id, imps); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func fanMap(got []RankedFile) map[string]int {
	m := make(map[string]int, len(got))
	for _, f := range got {
		m[f.RelPath] = f.Count
	}
	return m
}

func TestTopByImportFanLanguagesAndRules(t *testing.T) {
	s, _ := newTestStore(t)

	// TypeScript / JavaScript: relative, barrel (index.ts), multi-segment subpath, and extensionless.
	addStructureFile(t, s, "packages/core/index.ts", "typescript", []string{"./index"}) // self-import must be ignored
	addStructureFile(t, s, "packages/core/util.ts", "typescript", nil)
	addStructureFile(t, s, "apps/web/a.ts", "typescript", []string{
		"../../packages/core",
		"../../packages/core/util",
		"../../packages/core/util.ts", // duplicate importer must count once
	})
	addStructureFile(t, s, "apps/web/b.ts", "typescript", []string{
		"../../packages/core/index.ts",
		"packages/core/util.js", // ESM .js specifier resolves to .ts
	})
	addStructureFile(t, s, "apps/web/c.ts", "typescript", []string{
		"../../packages/core",
	})

	// Python: dotted, relative, and __init__.py barrel.
	addStructureFile(t, s, "pkg/shared/__init__.py", "python", nil)
	addStructureFile(t, s, "pkg/shared/helpers.py", "python", nil)
	addStructureFile(t, s, "pkg/app1.py", "python", []string{"pkg.shared.helpers", ".shared"})
	addStructureFile(t, s, "pkg/app2.py", "python", []string{"pkg.shared.helpers", ".shared"})

	// Go: module package imports match representative file; stdlib imports do NOT false-match.
	addStructureFile(t, s, "fmt/fmt.go", "go", nil)
	addStructureFile(t, s, "os/os.go", "go", nil)
	addStructureFile(t, s, "internal/store/other.go", "go", nil)
	addStructureFile(t, s, "internal/store/store.go", "go", nil)
	addStructureFile(t, s, "cmd/a/main.go", "go", []string{"example.com/app/internal/store", "fmt", "os"})
	addStructureFile(t, s, "cmd/b/main.go", "go", []string{"example.com/app/internal/store", "fmt", "os"})

	// Go top-level package dir matched by final segment when import contains "/".
	addStructureFile(t, s, "logutil/logutil.go", "go", nil)
	addStructureFile(t, s, "cmd/c/main.go", "go", []string{"example.com/app/logutil"})
	addStructureFile(t, s, "cmd/d/main.go", "go", []string{"example.com/app/logutil"})

	// Java: dotted import suffix matching under src/main/java/.
	addStructureFile(t, s, "src/main/java/com/acme/Foo.java", "java", nil)
	addStructureFile(t, s, "src/main/java/com/acme/A.java", "java", []string{"com.acme.Foo"})
	addStructureFile(t, s, "src/main/java/com/acme/B.java", "java", []string{"com.acme.Foo"})

	// Rust: crate:: imports matching mod.rs and .rs.
	addStructureFile(t, s, "src/net/mod.rs", "rust", nil)
	addStructureFile(t, s, "src/net/client.rs", "rust", nil)
	addStructureFile(t, s, "src/a.rs", "rust", []string{"crate::net", "crate::net::client"})
	addStructureFile(t, s, "src/b.rs", "rust", []string{"crate::net", "crate::net::client"})

	// C/C++: local header without "/" and path-based #include.
	addStructureFile(t, s, "src/local.h", "c", nil)
	addStructureFile(t, s, "src/c1.c", "c", []string{`"local.h"`, `"net/proto.h"`})
	addStructureFile(t, s, "src/c2.c", "c", []string{`"local.h"`, `"net/proto.h"`})
	addStructureFile(t, s, "include/net/proto.h", "c", nil)

	// Single importer must be excluded (cnt > 1 threshold).
	addStructureFile(t, s, "lonely/only_one.ts", "typescript", nil)
	addStructureFile(t, s, "apps/web/d.ts", "typescript", []string{"../../lonely/only_one"})

	res, err := s.Structure(50)
	if err != nil {
		t.Fatal(err)
	}
	got := fanMap(res.TopByImportFan)

	want := map[string]int{
		"packages/core/index.ts":          3,
		"packages/core/util.ts":           2,
		"pkg/shared/__init__.py":          2,
		"pkg/shared/helpers.py":           2,
		"internal/store/store.go":         2,
		"logutil/logutil.go":              2,
		"src/main/java/com/acme/Foo.java": 2,
		"src/net/mod.rs":                  2,
		"src/net/client.rs":               2,
		"src/local.h":                     2,
		"include/net/proto.h":             2,
	}
	for path, wantCount := range want {
		if got[path] != wantCount {
			t.Errorf("TopByImportFan[%q] = %d, want %d (all=%v)", path, got[path], wantCount, got)
		}
	}
	for _, forbidden := range []string{"fmt/fmt.go", "os/os.go", "internal/store/other.go", "lonely/only_one.ts"} {
		if c, ok := got[forbidden]; ok {
			t.Errorf("TopByImportFan unexpectedly included %q with count %d", forbidden, c)
		}
	}

	// Verify deterministic ordering: Count DESC, RelPath ASC.
	for i := 1; i < len(res.TopByImportFan); i++ {
		prev, cur := res.TopByImportFan[i-1], res.TopByImportFan[i]
		if prev.Count < cur.Count || (prev.Count == cur.Count && prev.RelPath > cur.RelPath) {
			t.Errorf("TopByImportFan not sorted at %d: %+v before %+v", i, prev, cur)
		}
	}

	// Verify limit is honored.
	limited, err := s.Structure(3)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited.TopByImportFan) != 3 {
		t.Errorf("Structure(3) returned %d TopByImportFan entries, want 3", len(limited.TopByImportFan))
	}
}

func TestTopByRefsDoesNotMultiplyDuplicateDefinitionsInSameFile(t *testing.T) {
	s, _ := newTestStore(t)

	id := addStructureFile(t, s, "a.ts", "typescript", nil)
	if err := s.InsertSymbols(id, []symbols.Symbol{
		{Name: "dup", Kind: "function", StartLine: 1, EndLine: 2, Depth: 0, Language: "typescript"},
		{Name: "dup", Kind: "function", StartLine: 4, EndLine: 5, Depth: 0, Language: "typescript"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertRefs(id, []symbols.Ref{
		{Name: "dup", Line: 10, Language: "typescript", Kind: symbols.RefKindCall},
		{Name: "dup", Line: 11, Language: "typescript", Kind: symbols.RefKindCall},
		{Name: "dup", Line: 12, Language: "typescript", Kind: symbols.RefKindCall},
	}); err != nil {
		t.Fatal(err)
	}

	res, err := s.Structure(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TopByRefs) != 1 {
		t.Fatalf("TopByRefs len = %d, want 1 (%+v)", len(res.TopByRefs), res.TopByRefs)
	}
	if res.TopByRefs[0].Count != 3 {
		t.Errorf("TopByRefs[0].Count = %d, want 3 (must not multiply by duplicate depth-0 defs)", res.TopByRefs[0].Count)
	}
}

func TestStructureScaleRegression(t *testing.T) {
	s, _ := newTestStore(t)
	now := time.Now()
	const numFiles = 500

	for i := range numFiles {
		rel := fmt.Sprintf("packages/pkg%d/file%d.ts", i%20, i)
		id, err := s.UpsertFile("/repo/"+rel, rel, "typescript", "hash", now, 100)
		if err != nil {
			t.Fatal(err)
		}
		var imps []symbols.Import
		for j := range 10 {
			target := (i + j + 1) % numFiles
			imps = append(imps, symbols.Import{
				RawPath:  fmt.Sprintf("../../packages/pkg%d/file%d", target%20, target),
				Language: "typescript",
			})
		}
		if err := s.InsertImports(id, imps); err != nil {
			t.Fatal(err)
		}
	}

	start := time.Now()
	res, err := s.Structure(10)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TopByImportFan) != 10 {
		t.Fatalf("TopByImportFan len = %d, want 10", len(res.TopByImportFan))
	}
	if elapsed > time.Second {
		t.Fatalf("Structure took %v on %d files x 10 imports, want < 1s", elapsed, numFiles)
	}
}
