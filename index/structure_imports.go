package index

import (
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type structureFile struct {
	id       int64
	relPath  string
	normPath string
	noExt    string
	dir      string
	base     string
	lang     string
}

var knownCodeExtensions = map[string]struct{}{
	".h":     {},
	".hpp":   {},
	".hh":    {},
	".hxx":   {},
	".c":     {},
	".cc":    {},
	".cpp":   {},
	".cxx":   {},
	".ts":    {},
	".tsx":   {},
	".mts":   {},
	".cts":   {},
	".js":    {},
	".jsx":   {},
	".mjs":   {},
	".cjs":   {},
	".py":    {},
	".go":    {},
	".rs":    {},
	".java":  {},
	".kt":    {},
	".scala": {},
	".php":   {},
	".rb":    {},
	".swift": {},
	".cs":    {},
	".dart":  {},
	".lua":   {},
	".ex":    {},
	".exs":   {},
}

func trimKnownExt(p string) string {
	ext := strings.ToLower(path.Ext(p))
	if _, ok := knownCodeExtensions[ext]; ok {
		return p[:len(p)-len(ext)]
	}
	return p
}

func isBarrelFile(lang, base string) bool {
	switch lang {
	case "javascript", "typescript", "tsx":
		switch base {
		case "index.js", "index.jsx", "index.ts", "index.tsx", "index.mjs", "index.cjs", "index.mts", "index.cts":
			return true
		}
	case "python":
		return base == "__init__.py"
	case "rust":
		return base == "mod.rs" || base == "lib.rs"
	}
	return false
}

func appendUniqueInt(slice []int, v int) []int {
	for _, x := range slice {
		if x == v {
			return slice
		}
	}
	return append(slice, v)
}

func appendAllUnique(dst, src []int) []int {
	for _, v := range src {
		dst = appendUniqueInt(dst, v)
	}
	return dst
}

func addMultiSuffixes(index map[string][]int, p string, fileIdx int) {
	if p == "" || p == "." {
		return
	}
	segs := strings.Split(p, "/")
	if len(segs) < 2 {
		return
	}
	for start := 0; start <= len(segs)-2; start++ {
		key := strings.Join(segs[start:], "/")
		index[key] = appendUniqueInt(index[key], fileIdx)
	}
}

type structureImportIndex struct {
	files       []structureFile
	fileByID    map[int64]int
	exactPath   map[string]int
	exactNoExt  map[string][]int
	exactBarrel map[string][]int
	goPkgFile   map[string]int
	multiSuffix map[string][]int
}

func newStructureImportIndex(files []structureFile) *structureImportIndex {
	idx := &structureImportIndex{
		files:       files,
		fileByID:    make(map[int64]int, len(files)),
		exactPath:   make(map[string]int, len(files)),
		exactNoExt:  make(map[string][]int, len(files)),
		exactBarrel: make(map[string][]int),
		goPkgFile:   make(map[string]int),
		multiSuffix: make(map[string][]int, len(files)*2),
	}

	for i := range files {
		f := &files[i]
		idx.fileByID[f.id] = i
		idx.exactPath[f.normPath] = i
		idx.exactNoExt[f.noExt] = appendUniqueInt(idx.exactNoExt[f.noExt], i)

		addMultiSuffixes(idx.multiSuffix, f.normPath, i)
		if f.noExt != f.normPath {
			addMultiSuffixes(idx.multiSuffix, f.noExt, i)
		}

		if isBarrelFile(f.lang, f.base) && f.dir != "." {
			idx.exactBarrel[f.dir] = appendUniqueInt(idx.exactBarrel[f.dir], i)
			addMultiSuffixes(idx.multiSuffix, f.dir, i)
		}

		if f.lang == "go" && !strings.HasSuffix(f.base, "_test.go") {
			existing, exists := idx.goPkgFile[f.dir]
			if !exists {
				idx.goPkgFile[f.dir] = i
			} else if f.dir != "." && f.base == path.Base(f.dir)+".go" {
				existingBase := files[existing].base
				if existingBase != path.Base(f.dir)+".go" {
					idx.goPkgFile[f.dir] = i
				}
			}
		}
	}

	return idx
}

func cleanRawImport(raw string) string {
	raw = strings.TrimSpace(raw)
	for len(raw) >= 2 {
		first, last := raw[0], raw[len(raw)-1]
		if (first == '"' && last == '"') ||
			(first == '\'' && last == '\'') ||
			(first == '`' && last == '`') ||
			(first == '<' && last == '>') {
			raw = strings.TrimSpace(raw[1 : len(raw)-1])
			continue
		}
		break
	}
	return raw
}

func (idx *structureImportIndex) matchExactPathLike(p string) []int {
	var hits []int
	if i, ok := idx.exactPath[p]; ok {
		hits = appendUniqueInt(hits, i)
	}
	hits = appendAllUnique(hits, idx.exactNoExt[p])
	hits = appendAllUnique(hits, idx.exactBarrel[p])
	if len(hits) == 0 {
		if noExt := trimKnownExt(p); noExt != p {
			hits = appendAllUnique(hits, idx.exactNoExt[noExt])
			hits = appendAllUnique(hits, idx.exactBarrel[noExt])
		}
	}
	return hits
}

func (idx *structureImportIndex) resolvePythonRelative(importerDir, raw string) []int {
	dots := 0
	for dots < len(raw) && raw[dots] == '.' {
		dots++
	}
	rem := raw[dots:]
	base := importerDir
	for i := 1; i < dots; i++ {
		if base == "." {
			return nil
		}
		base = path.Dir(base)
	}
	target := base
	if rem != "" {
		remPath := strings.ReplaceAll(rem, ".", "/")
		if base == "." {
			target = path.Clean(remPath)
		} else {
			target = path.Clean(path.Join(base, remPath))
		}
	}
	if target == "." || target == ".." || strings.HasPrefix(target, "../") {
		return nil
	}
	var hits []int
	hits = appendAllUnique(hits, idx.exactNoExt[target])
	hits = appendAllUnique(hits, idx.exactBarrel[target])
	return hits
}

func normalizeNonRelativeImport(raw string) string {
	norm := strings.ReplaceAll(raw, "::", "/")
	for _, prefix := range []string{"crate/", "self/", "super/"} {
		if strings.HasPrefix(norm, prefix) {
			norm = strings.TrimPrefix(norm, prefix)
			break
		}
	}
	norm = strings.TrimPrefix(norm, "/")
	norm = strings.TrimSuffix(norm, "/")
	if norm == "" {
		return ""
	}
	// Convert dotted module names (Python, Java, Kotlin, etc.) to slash form
	// unless the path already uses slashes or ends with a known file extension.
	if !strings.Contains(norm, "/") && strings.Contains(norm, ".") && trimKnownExt(norm) == norm {
		norm = strings.ReplaceAll(norm, ".", "/")
	}
	norm = path.Clean(norm)
	if norm == "." || norm == ".." || strings.HasPrefix(norm, "../") {
		return ""
	}
	return norm
}

func (idx *structureImportIndex) matchKey(key string, origHasSlash, includeSuffix bool) []int {
	var hits []int
	if i, ok := idx.exactPath[key]; ok {
		hits = appendUniqueInt(hits, i)
	}
	hits = appendAllUnique(hits, idx.exactNoExt[key])
	hits = appendAllUnique(hits, idx.exactBarrel[key])
	if origHasSlash {
		if i, ok := idx.goPkgFile[key]; ok {
			hits = appendUniqueInt(hits, i)
		}
	}
	if includeSuffix {
		hits = appendAllUnique(hits, idx.multiSuffix[key])
	}
	return hits
}

func (idx *structureImportIndex) matchMultiSuffix(norm, normNoExt string, origHasSlash bool) []int {
	segs := strings.Split(norm, "/")
	if len(segs) < 2 {
		return nil
	}
	segsNoExt := strings.Split(normNoExt, "/")
	for start := 0; start <= len(segs)-2; start++ {
		suf := strings.Join(segs[start:], "/")
		hits := idx.matchKey(suf, origHasSlash, true)
		if start < len(segsNoExt)-1 {
			if sufNoExt := strings.Join(segsNoExt[start:], "/"); sufNoExt != suf {
				hits = appendAllUnique(hits, idx.exactNoExt[sufNoExt])
				hits = appendAllUnique(hits, idx.exactBarrel[sufNoExt])
				hits = appendAllUnique(hits, idx.multiSuffix[sufNoExt])
			}
		}
		if len(hits) > 0 {
			return hits
		}
	}
	return nil
}

func (idx *structureImportIndex) resolveImportTargets(importer structureFile, rawPath string) []int {
	raw := cleanRawImport(rawPath)
	if raw == "" {
		return nil
	}
	raw = strings.ReplaceAll(raw, "\\", "/")

	// Relative JS/TS/C/etc. paths: "./foo", "../bar"
	if strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") {
		joined := path.Clean(path.Join(importer.dir, raw))
		if joined == "." || joined == ".." || strings.HasPrefix(joined, "../") {
			return nil
		}
		return idx.matchExactPathLike(joined)
	}

	// Python relative imports: ".foo", "..bar", "."
	if importer.lang == "python" && strings.HasPrefix(raw, ".") {
		return idx.resolvePythonRelative(importer.dir, raw)
	}

	// C/C++ local #include without "/" (e.g. "local.h")
	if (importer.lang == "c" || importer.lang == "cpp") && !strings.Contains(raw, "/") {
		joined := path.Clean(path.Join(importer.dir, raw))
		if i, ok := idx.exactPath[joined]; ok {
			return []int{i}
		}
	}

	origHasSlash := strings.Contains(raw, "/")
	norm := normalizeNonRelativeImport(raw)
	if norm == "" {
		return nil
	}
	normNoExt := trimKnownExt(norm)

	// Tier 1: exact repo-relative match.
	hits := idx.matchKey(norm, origHasSlash, false)
	if normNoExt != norm {
		hits = appendAllUnique(hits, idx.exactNoExt[normNoExt])
		hits = appendAllUnique(hits, idx.exactBarrel[normNoExt])
	}
	if len(hits) == 0 && importer.lang == "rust" {
		srcKey := "src/" + norm
		hits = appendAllUnique(hits, idx.exactNoExt[srcKey])
		hits = appendAllUnique(hits, idx.exactBarrel[srcKey])
	}
	if len(hits) > 0 {
		return hits
	}

	// Tier 2: longest >= 2-segment suffix match.
	if hits = idx.matchMultiSuffix(norm, normNoExt, origHasSlash); len(hits) > 0 {
		return hits
	}

	// Tier 3: Go final-segment fallback for slash-qualified imports (skips
	// single-segment stdlib imports like "fmt", "os", "path").
	if origHasSlash && importer.lang == "go" {
		segs := strings.Split(norm, "/")
		if i, ok := idx.goPkgFile[segs[len(segs)-1]]; ok {
			return []int{i}
		}
	}

	return nil
}

// topByImportFan computes the most-imported files in O(|files| + |imports|)
// time using in-memory hash lookups instead of a quadratic SQL LIKE join.
func (s *Store) topByImportFan(limit int) ([]RankedFile, error) {
	fileRows, err := s.db.Query("SELECT id, rel_path, language FROM files ORDER BY rel_path")
	if err != nil {
		return nil, err
	}
	var files []structureFile
	for fileRows.Next() {
		var f structureFile
		if err := fileRows.Scan(&f.id, &f.relPath, &f.lang); err != nil {
			continue
		}
		f.normPath = strings.TrimPrefix(filepath.ToSlash(f.relPath), "./")
		f.noExt = trimKnownExt(f.normPath)
		f.dir = path.Dir(f.normPath)
		f.base = path.Base(f.normPath)
		files = append(files, f)
	}
	fileRows.Close()
	if err := fileRows.Err(); err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, nil
	}

	idx := newStructureImportIndex(files)
	importers := make([]map[int64]struct{}, len(files))

	impRows, err := s.db.Query("SELECT file_id, raw_path FROM imports")
	if err != nil {
		return nil, err
	}
	for impRows.Next() {
		var importerID int64
		var rawPath string
		if err := impRows.Scan(&importerID, &rawPath); err != nil {
			continue
		}
		importerIdx, ok := idx.fileByID[importerID]
		if !ok {
			continue
		}
		targets := idx.resolveImportTargets(files[importerIdx], rawPath)
		for _, targetIdx := range targets {
			if files[targetIdx].id == importerID {
				continue
			}
			if importers[targetIdx] == nil {
				importers[targetIdx] = make(map[int64]struct{})
			}
			importers[targetIdx][importerID] = struct{}{}
		}
	}
	impRows.Close()
	if err := impRows.Err(); err != nil {
		return nil, err
	}

	var ranked []RankedFile
	for i, seen := range importers {
		if len(seen) > 1 {
			ranked = append(ranked, RankedFile{
				RelPath:  files[i].relPath,
				Language: files[i].lang,
				Count:    len(seen),
			})
		}
	}
	sort.Slice(ranked, func(a, b int) bool {
		if ranked[a].Count != ranked[b].Count {
			return ranked[a].Count > ranked[b].Count
		}
		return ranked[a].RelPath < ranked[b].RelPath
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	return ranked, nil
}
