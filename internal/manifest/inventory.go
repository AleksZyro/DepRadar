package manifest

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
)

const maxManifestBytes = 32 << 20

func Inventory(ctx context.Context, root *os.Root, recursive bool, ecosystem model.Ecosystem, skipDirs ...string) (model.Inventory, error) {
	found, warnings, err := discovery.Find(ctx, root.FS(), recursive, skipDirs...)
	inv := inventoryBuilder{model.Inventory{Warnings: warnings}}
	if err != nil {
		return inv.Inventory, err
	}
	grouped := make(map[string][]discovery.Manifest)
	for _, f := range found {
		if ecosystem == "" || f.Ecosystem == ecosystem {
			dir := path.Dir(f.Path)
			grouped[dir] = append(grouped[dir], f)
		}
	}
	dirs := make([]string, 0, len(grouped))
	for dir := range grouped {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return inv.Inventory, err
		}
		project := model.Project{Path: dir}
		ecosystems := make(map[model.Ecosystem]bool)
		var npm, lock string
		for _, f := range grouped[dir] {
			ecosystems[f.Ecosystem] = true
			switch path.Base(f.Path) {
			case "package.json":
				npm = f.Path
			case "package-lock.json":
				lock = f.Path
			default:
				parsed := load(root, f.Path, parser(f))
				if path.Base(f.Path) == "requirements.txt" {
					parsed = loadRequirements(root, f.Path)
				}
				if f.Ecosystem == model.NuGet && parsed.err == nil {
					versions, props, err := loadNuGetCentral(root, dir)
					if err != nil {
						inv.warn(props, err)
					} else {
						parsed.deps = applyNuGetCentral(parsed.deps, versions)
					}
				}
				inv.add(dir, f, parsed, "")
			}
		}
		if npm != "" || lock != "" {
			declarations := parsed{}
			if npm != "" {
				declarations = load(root, npm, parseNPM)
				inv.warn(npm, declarations.err)
			}
			if lock != "" {
				resolved := load(root, lock, func(data []byte) ([]model.Dependency, error) {
					return applyNPMLock(declarations.deps, data)
				})
				inv.warn(lock, resolved.err)
				if resolved.err == nil {
					declarations.deps = resolved.deps
				}
			}
			if npm == "" || declarations.err != nil {
				npm = lock
			}
			inv.add(dir, discovery.Manifest{Path: npm, Ecosystem: model.NPM}, parsed{deps: declarations.deps}, lock)
		}
		for eco := range ecosystems {
			project.Ecosystems = append(project.Ecosystems, eco)
		}
		sort.Slice(project.Ecosystems, func(i, j int) bool { return project.Ecosystems[i] < project.Ecosystems[j] })
		inv.Projects = append(inv.Projects, project)
	}
	sort.Strings(inv.Warnings)
	return inv.Inventory, nil
}

func loadNuGetCentral(root *os.Root, dir string) (map[string]string, string, error) {
	for current := dir; ; current = path.Dir(current) {
		name := path.Join(current, "Directory.Packages.props")
		local := filepath.FromSlash(name)
		info, err := root.Lstat(local)
		if err == nil {
			if !info.Mode().IsRegular() {
				return nil, name, errInvalidManifest
			}
			file, err := root.Open(local)
			if err != nil {
				return nil, name, err
			}
			defer file.Close()
			info, err = file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				return nil, name, errInvalidManifest
			}
			data, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
			if err != nil || len(data) > maxManifestBytes {
				return nil, name, errInvalidManifest
			}
			versions, err := parseNuGetCentral(data)
			return versions, name, err
		}
		if !os.IsNotExist(err) {
			return nil, name, err
		}
		if current == "." || current == "" {
			return nil, "", nil
		}
	}
}

type parseFunc func([]byte) ([]model.Dependency, error)

func parser(f discovery.Manifest) parseFunc {
	switch path.Base(f.Path) {
	case "go.mod":
		return parseGoMod
	case "requirements.txt":
		return parseRequirements
	case "pyproject.toml":
		return parsePyProject
	default:
		return parseNuGet
	}
}

type parsed struct {
	deps []model.Dependency
	err  error
}

func load(root *os.Root, name string, parse parseFunc) parsed {
	local := filepath.FromSlash(name)
	info, err := root.Lstat(local)
	if err != nil || !info.Mode().IsRegular() {
		return parsed{err: errInvalidManifest}
	}
	file, err := root.Open(local)
	if err != nil {
		return parsed{err: err}
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return parsed{err: errInvalidManifest}
	}
	data, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil || len(data) > maxManifestBytes {
		return parsed{err: errInvalidManifest}
	}
	deps, err := parse(data)
	return parsed{deps: deps, err: err}
}

type inventoryBuilder struct{ model.Inventory }

func (inv *inventoryBuilder) warn(file string, err error) {
	if err != nil {
		inv.Warnings = append(inv.Warnings, fmt.Sprintf("cannot read or parse manifest %q", file))
	}
}

func (inv *inventoryBuilder) add(dir string, file discovery.Manifest, p parsed, lock string) {
	inv.warn(file.Path, p.err)
	for _, dep := range p.deps {
		dep.Project, dep.Ecosystem, dep.Manifest = dir, file.Ecosystem, file.Path
		if dep.Resolved != "" {
			dep.Lockfile = lock
		}
		inv.Dependencies = append(inv.Dependencies, dep)
	}
}
