package manifest

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
)

const maxRequirementIncludes = 128

const maxRequirementTreeBytes = 32 << 20

func loadRequirements(root *os.Root, name string) parsed {
	state := requirementIncludeState{root: root, seen: make(map[string]bool), active: make(map[string]bool)}
	deps, err := state.read(name)
	return parsed{deps: deps, err: err}
}

type requirementIncludeState struct {
	root   *os.Root
	seen   map[string]bool
	active map[string]bool
	bytes  int64
}

func (s *requirementIncludeState) read(name string) ([]model.Dependency, error) {
	if !fs.ValidPath(name) {
		return nil, fmt.Errorf("requirements include escapes scan root")
	}
	if s.active[name] {
		return nil, fmt.Errorf("requirements include cycle at %q", name)
	}
	if s.seen[name] {
		return nil, nil
	}
	if len(s.seen) >= maxRequirementIncludes {
		return nil, fmt.Errorf("too many requirements include files")
	}
	s.seen[name] = true
	s.active[name] = true
	defer delete(s.active, name)
	info, err := s.root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("requirements include %q is not a regular file", name)
	}
	file, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil || len(data) > maxManifestBytes {
		return nil, fmt.Errorf("cannot read requirements include %q", name)
	}
	s.bytes += int64(len(data))
	if s.bytes > maxRequirementTreeBytes {
		return nil, fmt.Errorf("requirements include tree exceeds 32 MiB")
	}
	body, includes, err := splitRequirementIncludes(string(data))
	if err != nil {
		return nil, fmt.Errorf("requirements file %q: %w", name, err)
	}
	if len(includes) == 0 {
		return parseRequirements(data)
	}
	deps, err := parseRequirements([]byte(body))
	if err != nil {
		return deps, err
	}
	for _, include := range includes {
		child := path.Clean(path.Join(path.Dir(name), include))
		if !fs.ValidPath(child) {
			return deps, fmt.Errorf("requirements include %q escapes scan root", include)
		}
		included, err := s.read(child)
		deps = append(deps, included...)
		if err != nil {
			return deps, err
		}
	}
	return deps, nil
}

func splitRequirementIncludes(data string) (string, []string, error) {
	var body strings.Builder
	var includes []string
	for _, line := range strings.Split(data, "\n") {
		trimmed := strings.TrimSpace(pythonComment.ReplaceAllString(line, ""))
		var value string
		switch {
		case strings.HasPrefix(trimmed, "-r "):
			value = strings.TrimSpace(strings.TrimPrefix(trimmed, "-r "))
		case strings.HasPrefix(trimmed, "--requirement="):
			value = strings.TrimSpace(strings.TrimPrefix(trimmed, "--requirement="))
		case strings.HasPrefix(trimmed, "--requirement "):
			value = strings.TrimSpace(strings.TrimPrefix(trimmed, "--requirement "))
		default:
			body.WriteString(line)
			body.WriteByte('\n')
			continue
		}
		value = strings.Trim(value, "\"'")
		if value == "" || strings.Contains(value, "://") || strings.HasPrefix(value, "-") {
			return body.String(), includes, fmt.Errorf("only relative local -r includes are supported")
		}
		includes = append(includes, value)
	}
	return body.String(), includes, nil
}
