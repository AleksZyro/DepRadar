package discovery

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// NormalizeSkipDir converts a CLI path to the slash-separated form used by fs.WalkDir.
func NormalizeSkipDir(dir string) (string, error) {
	slashed := strings.ReplaceAll(dir, `\`, "/")
	name := path.Clean(slashed)
	hasDrivePrefix := len(name) >= 2 && name[1] == ':'
	if name == "." || !fs.ValidPath(name) || hasDrivePrefix || strings.ContainsRune(name, 0) || slices.Contains(strings.Split(slashed, "/"), "..") {
		return "", fmt.Errorf("invalid --skip-dir %q: expected a directory path relative to the scan root", dir)
	}
	return name, nil
}

func excluded(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".hg", ".svn", "node_modules", ".venv", "venv", "vendor",
		"bin", "obj", "build", "dist", "out", "target", ".next", ".nuxt",
		".turbo", "coverage", "__pycache__", ".tox", ".pytest_cache", ".mypy_cache":
		return true
	default:
		return false
	}
}
