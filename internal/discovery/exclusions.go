package discovery

import "strings"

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
