package manifest

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
	pep440 "github.com/aquasecurity/go-pep440-version"
)

const (
	maxRequirementFiles = 128
	maxRequirementDepth = 32
)

var pythonNameSeparators = regexp.MustCompile(`[-_.]+`)

func pythonNameKey(name string) string {
	return pythonNameSeparators.ReplaceAllString(strings.ToLower(name), "-")
}

type requirementFile struct {
	path       string
	constraint bool
}

type constraintPin struct {
	current string
	version pep440.Version
	valid   bool
}

type requirementGraph struct {
	root        *os.Root
	ctx         context.Context
	skipDirs    []string
	inv         *inventoryBuilder
	active      map[string]bool
	visited     map[requirementFile]bool
	constraints map[string]constraintPin
	deps        []model.Dependency
	bytes       int
}

func (inv *inventoryBuilder) readRequirements(ctx context.Context, root *os.Root, name string, skipDirs []string) parsed {
	g := requirementGraph{
		root: root, ctx: ctx, skipDirs: skipDirs, inv: inv,
		active: make(map[string]bool), visited: make(map[requirementFile]bool), constraints: make(map[string]constraintPin),
	}
	g.visit(requirementFile{path: name}, 0)
	for i := range g.deps {
		g.applyConstraint(&g.deps[i])
	}
	return parsed{deps: g.deps}
}

func (g *requirementGraph) visit(file requirementFile, depth int) {
	if g.ctx.Err() != nil {
		return
	}
	manifest := discovery.Manifest{Path: file.path, Ecosystem: model.Python}
	key := file
	if runtime.GOOS == "windows" {
		key.path = strings.ToLower(key.path)
	}
	if g.active[key.path] {
		g.inv.diagnostic(manifest, "circular requirements or constraint include")
		return
	}
	if g.visited[key] {
		return
	}
	if depth >= maxRequirementDepth || len(g.visited) >= maxRequirementFiles || g.bytes >= maxManifestBytes {
		g.inv.diagnostic(manifest, "requirements include limit exceeded")
		return
	}
	g.active[key.path], g.visited[key] = true, true
	defer delete(g.active, key.path)
	data, err := readManifest(g.root, file.path)
	if err != nil {
		g.inv.warn(manifest, err)
		return
	}
	g.bytes += len(data)
	if g.bytes > maxManifestBytes {
		g.inv.diagnostic(manifest, "requirements include size limit exceeded")
		return
	}
	err = requirementLines(data, func(line string, n int) {
		if g.ctx.Err() != nil || line == "" {
			return
		}
		if include, constraint, ok := requirementInclude(line); ok {
			name, ok := rootedRequirementPath(g.root, path.Dir(file.path), include, g.skipDirs)
			if !ok || (file.constraint && !constraint) {
				g.inv.diagnostic(manifest, fmt.Sprintf("unsupported requirements include at line %d", n))
				return
			}
			g.visit(requirementFile{path: name, constraint: constraint}, depth+1)
			return
		}
		dep, ok := pythonDependency(line)
		if file.constraint {
			g.addConstraint(manifest, dep, ok, line, n)
		} else if ok {
			dep.Manifest = file.path
			g.deps = append(g.deps, dep)
		} else if !strings.HasPrefix(line, "-") {
			g.inv.diagnostic(manifest, fmt.Sprintf("unsupported or malformed requirement at line %d", n))
		}
	})
	g.inv.warn(manifest, err)
}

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
	raw = strings.ReplaceAll(raw, `\`, "/")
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

func (g *requirementGraph) addConstraint(file discovery.Manifest, dep model.Dependency, named bool, raw string, line int) {
	version, err := pep440.Parse(dep.Current)
	head, _, marked := strings.Cut(raw, ";")
	valid := named && dep.Kind == model.Exact && err == nil && !marked && !strings.Contains(head, "[")
	if !valid {
		g.inv.diagnostic(file, fmt.Sprintf("unsupported Python constraint at line %d; expected an unconditional exact pin", line))
	}
	if !named {
		return
	}
	key := pythonNameKey(dep.Name)
	if old, exists := g.constraints[key]; exists {
		if !old.valid || !valid || old.version.Compare(version) != 0 {
			g.constraints[key] = constraintPin{}
			g.inv.diagnostic(file, fmt.Sprintf("conflicting Python constraint at line %d", line))
		}
		return
	}
	g.constraints[key] = constraintPin{current: dep.Current, version: version, valid: valid}
}

func (g *requirementGraph) applyConstraint(dep *model.Dependency) {
	pin, ok := g.constraints[pythonNameKey(dep.Name)]
	if !ok || dep.Skip != "" {
		return
	}
	matches := pin.valid
	if matches {
		switch dep.Kind {
		case model.Exact:
			v, err := pep440.Parse(dep.Current)
			matches = err == nil && v.Compare(pin.version) == 0
		case model.Range:
			rangeSpec, err := pep440.NewSpecifiers(dep.Declared)
			matches = err == nil && rangeSpec.Check(pin.version)
		}
	}
	if !matches {
		dep.Current, dep.Source, dep.Skip = "", "", "Python constraint is unsupported or conflicts with the requirement"
		g.inv.diagnostic(discovery.Manifest{Path: dep.Manifest, Ecosystem: model.Python}, dep.Skip)
	} else if dep.Kind != model.Exact {
		dep.Current, dep.Source = pin.current, "constraint"
	}
}
