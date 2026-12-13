package discovery

import (
	"fmt"
	"io/fs"
	"path"
	"runtime"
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

// AllowsReferencedFile applies the directory exclusions to explicitly referenced files.
func AllowsReferencedFile(name string, skipDirs []string) bool {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") {
		return false
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if excluded(path.Base(dir)) || skipsDir(skipDirs, dir) {
			return false
		}
	}
	return true
}

func skipsDir(skipDirs []string, name string) bool {
	if runtime.GOOS == "windows" {
		return slices.ContainsFunc(skipDirs, func(skip string) bool { return strings.EqualFold(skip, name) })
	}
	return slices.Contains(skipDirs, name)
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
