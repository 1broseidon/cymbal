package index

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/1broseidon/cymbal/symbols"
)

func benchmarkStore(b *testing.B) *Store {
	b.Helper()
	s, err := OpenStore(filepath.Join(b.TempDir(), "index.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { s.Close() })
	return s
}

func BenchmarkImpactCallSites(b *testing.B) {
	for _, sites := range []int{20, 1000} {
		b.Run(fmt.Sprintf("sites=%d", sites), func(b *testing.B) {
			s := benchmarkStore(b)
			id, err := s.UpsertFile("/repo/callers.go", "callers.go", "go", "hash", time.Now(), 100)
			if err != nil {
				b.Fatal(err)
			}
			var defs []symbols.Symbol
			var refs []symbols.Ref
			for i := range 20 {
				start := i*100 + 1
				defs = append(defs, symbols.Symbol{Name: fmt.Sprintf("Caller%d", i), Kind: "function", StartLine: start, EndLine: start + 99, Language: "go"})
				for j := range sites / 20 {
					refs = append(refs, symbols.Ref{Name: "Target", Line: start + j + 1, Language: "go", Kind: symbols.RefKindCall})
				}
			}
			if err := s.InsertSymbols(id, defs); err != nil {
				b.Fatal(err)
			}
			if err := s.InsertRefs(id, refs); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				rows, err := s.FindImpact("Target", 1, 100)
				if err != nil || len(rows) != 20 {
					b.Fatalf("impact: %d callers, %v", len(rows), err)
				}
			}
		})
	}
}

func BenchmarkGraphUnrelatedSymbols(b *testing.B) {
	for _, unrelated := range []int{0, 10000} {
		b.Run(fmt.Sprintf("unrelated=%d", unrelated), func(b *testing.B) {
			s := benchmarkStore(b)
			id, err := s.UpsertFile("/repo/main.go", "main.go", "go", "hash", time.Now(), 100)
			if err != nil {
				b.Fatal(err)
			}
			defs := []symbols.Symbol{{Name: "Root", Kind: "function", StartLine: 1, EndLine: 2, Language: "go"}}
			for i := range unrelated {
				defs = append(defs, symbols.Symbol{Name: fmt.Sprintf("Unrelated%d", i), Kind: "function", StartLine: 10 + i*2, EndLine: 11 + i*2, Language: "go"})
			}
			if err := s.InsertSymbols(id, defs); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				g, err := s.BuildGraph(GraphQuery{Symbol: "Root", Direction: GraphDirectionDown, Depth: 1})
				if err != nil || len(g.Nodes) != 1 {
					b.Fatalf("graph: %v, %v", g, err)
				}
			}
		})
	}
}

func BenchmarkStructure(b *testing.B) {
	for _, numFiles := range []int{50, 500} {
		b.Run(fmt.Sprintf("files=%d", numFiles), func(b *testing.B) {
			s := benchmarkStore(b)
			now := time.Now()
			for i := range numFiles {
				rel := fmt.Sprintf("packages/pkg%d/file%d.ts", i%20, i)
				id, err := s.UpsertFile("/repo/"+rel, rel, "typescript", "hash", now, 100)
				if err != nil {
					b.Fatal(err)
				}
				defs := []symbols.Symbol{
					{Name: fmt.Sprintf("Fn%d", i), Kind: "function", StartLine: 1, EndLine: 10, Depth: 0, Language: "typescript"},
				}
				var imps []symbols.Import
				var refs []symbols.Ref
				for j := range 10 {
					target := (i + j + 1) % numFiles
					imps = append(imps, symbols.Import{
						RawPath:  fmt.Sprintf("../../packages/pkg%d/file%d", target%20, target),
						Language: "typescript",
					})
					refs = append(refs, symbols.Ref{
						Name:     fmt.Sprintf("Fn%d", target),
						Line:     j + 1,
						Language: "typescript",
						Kind:     symbols.RefKindCall,
					})
				}
				if err := s.InsertSymbols(id, defs); err != nil {
					b.Fatal(err)
				}
				if err := s.InsertImports(id, imps); err != nil {
					b.Fatal(err)
				}
				if err := s.InsertRefs(id, refs); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				res, err := s.Structure(10)
				if err != nil || len(res.TopByImportFan) != 10 {
					b.Fatalf("structure: fan=%d, err=%v", len(res.TopByImportFan), err)
				}
			}
		})
	}
}
