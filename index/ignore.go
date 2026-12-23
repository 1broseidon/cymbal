package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// IgnoreFileName is the optional repo-root file listing path patterns to exclude
// during indexing. Keeping exclusions in the repository lets them travel across
// git worktrees, clones, and CI runs instead of living only in one SQLite DB.
const IgnoreFileName = ".cymbalignore"

// LoadIgnoreFile reads repo-relative exclude patterns from <root>/.cymbalignore.
// It returns (nil, nil) when the file does not exist.
func LoadIgnoreFile(root string) ([]string, error) {
	path := filepath.Join(root, IgnoreFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading %s: %w", IgnoreFileName, err)
	}

	content := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	lines := strings.Split(content, "\n")
	var patterns []string
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns, nil
}

// mergeExcludes combines exclude pattern slices and removes duplicates while
// preserving first-seen order.
func mergeExcludes(groups ...[]string) []string {
	var merged []string
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, pattern := range group {
			if _, ok := seen[pattern]; ok {
				continue
			}
			seen[pattern] = struct{}{}
			merged = append(merged, pattern)
		}
	}
	return merged
}
