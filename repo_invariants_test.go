package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/1broseidon/cymbal/lang"
)

const modulePrefix = "github.com/1broseidon/cymbal/"

func walkProdGoFiles(t *testing.T, fn func(rel string)) {
	t.Helper()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" || filepath.ToSlash(path) == "internal/tsgrammars" || (strings.HasPrefix(d.Name(), ".") && path != ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fn(filepath.ToSlash(path))
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

// TestNoUnexpectedInitFunctions enforces explicit wiring: init() is only
// allowed for Cobra subcommand registration in cmd/.
func TestNoUnexpectedInitFunctions(t *testing.T) {
	fset := token.NewFileSet()
	walkProdGoFiles(t, func(rel string) {
		if strings.HasPrefix(rel, "cmd/") {
			return
		}
		f, err := parser.ParseFile(fset, rel, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if ok && fd.Recv == nil && fd.Name.Name == "init" {
				t.Errorf("%s: unexpected func init() (register explicitly instead)", rel)
			}
		}
	})
}

// TestImportBoundaries enforces package layering under plain `go test` even
// when golangci-lint is not run.
func TestImportBoundaries(t *testing.T) {
	allInternal := []string{"cmd", "index", "parser", "walker", "lang", "symbols", "internal/pathmatch", "internal/updatecheck", "bench"}
	deniedByDir := map[string][]string{
		"symbols":              allInternal,
		"internal/pathmatch":   allInternal,
		"internal/updatecheck": allInternal,
		"lang":                 {"cmd", "index", "parser", "walker", "symbols", "internal/pathmatch", "internal/updatecheck", "bench"},
		"parser":               {"cmd", "index", "walker", "internal/pathmatch", "internal/updatecheck", "bench"},
		"walker":               {"cmd", "index", "parser", "symbols", "internal/updatecheck", "bench"},
		"index":                {"cmd", "internal/updatecheck", "bench"},
		"bench":                {"cmd"},
	}

	fset := token.NewFileSet()
	walkProdGoFiles(t, func(rel string) {
		dir := filepath.ToSlash(filepath.Dir(rel))
		denied := deniedByDir[dir]
		if len(denied) == 0 {
			return
		}
		f, err := parser.ParseFile(fset, rel, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports %s: %v", rel, err)
		}
		for _, imp := range f.Imports {
			pkg, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			for _, bad := range denied {
				if pkg == modulePrefix+bad || strings.HasPrefix(pkg, modulePrefix+bad+"/") {
					t.Errorf("%s imports forbidden package %q", rel, pkg)
				}
			}
		}
	})
}

// TestLanguageRegistryIntegrity verifies every registered language has a name,
// at least one file or shebang matcher, and a non-nil grammar when parseable.
func TestLanguageRegistryIntegrity(t *testing.T) {
	langs := lang.Default.All()
	if len(langs) == 0 {
		t.Fatal("lang.Default has no registered languages")
	}
	seen := make(map[string]bool, len(langs))
	for _, l := range langs {
		if l.Name == "" {
			t.Error("registered language with empty Name")
			continue
		}
		if seen[l.Name] {
			t.Errorf("duplicate language %q", l.Name)
		}
		seen[l.Name] = true
		if len(l.Extensions) == 0 && len(l.Filenames) == 0 && len(l.Interpreters) == 0 {
			t.Errorf("language %q has no extensions, filenames, or shebangs", l.Name)
		}
		if l.Parseable() && lang.Default.TreeSitter(l.Name) == nil {
			t.Errorf("language %q reports Parseable()=true but TreeSitter returned nil", l.Name)
		}
	}
}
