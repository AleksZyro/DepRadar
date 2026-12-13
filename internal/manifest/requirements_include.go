package manifest

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/discovery"
)

func requirementInclude(line string) (name string, constraint, ok bool) {
	for _, option := range []struct {
		short, long string
		constraint  bool
	}{{"-r", "--requirement", false}, {"-c", "--constraint", true}} {
		if arg, found := strings.CutPrefix(line, option.long); found {
			if arg == "" || strings.ContainsRune("= \t", rune(arg[0])) {
				return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), "=")), option.constraint, true
			}
		} else if arg, found := strings.CutPrefix(line, option.short); found {
			return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), "=")), option.constraint, true
		}
	}
	return "", false, false
}

func rootedRequirementPath(root *os.Root, dir, raw string, skipDirs []string) (string, bool) {
	if len(raw) >= 2 && (raw[0] == '\'' || raw[0] == '"') && raw[len(raw)-1] == raw[0] {
		raw = raw[1 : len(raw)-1]
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	name := path.Join(dir, raw)
	if raw == "" || path.IsAbs(raw) || strings.ContainsAny(raw, ":\x00$'\"") || !discovery.AllowsReferencedFile(name, skipDirs) {
		return "", false
	}
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		info, err := root.Lstat(filepath.FromSlash(parent))
		if err != nil || !info.IsDir() {
			return "", false
		}
	}
	return name, true
}
