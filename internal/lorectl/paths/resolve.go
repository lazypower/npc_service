package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var allowedExtensions = map[string]bool{
	".md":  true,
	".txt": true,
}

// ResolveTargets accepts a file or directory path and returns
// a sorted list of markdown/text file paths.
func ResolveTargets(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat path: %w", err)
	}

	if !info.IsDir() {
		if !isAllowedFile(path) {
			return nil, fmt.Errorf("unsupported file extension: %s", filepath.Ext(path))
		}
		return []string{path}, nil
	}

	var targets []string
	err = filepath.WalkDir(path, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if isHiddenPath(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			return nil
		}

		if isAllowedFile(p) {
			targets = append(targets, p)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk directory: %w", err)
	}

	if len(targets) == 0 {
		return nil, fmt.Errorf("no .md/.txt files found under %s", path)
	}

	sort.Strings(targets)
	return targets, nil
}

func isAllowedFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return allowedExtensions[ext]
}

func isHiddenPath(name string) bool {
	return strings.HasPrefix(name, ".")
}
