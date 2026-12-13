package manifest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
)

const maxManifestBytes = 32 << 20

func Inventory(ctx context.Context, root *os.Root, recursive bool, ecosystem model.Ecosystem, skipDirs ...string) (model.Inventory, error) {
	found, warnings, err := discovery.Find(ctx, root.FS(), recursive, skipDirs...)
	inv := inventoryBuilder{
		Inventory:  model.Inventory{Warnings: warnings},
		seen:       make(map[model.Diagnostic]bool),
		alternates: make(map[string]alternateNPMLock),
		central:    make(map[string]centralVersions),
	}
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
			case "requirements.txt":
				inv.add(dir, f, inv.readRequirements(ctx, root, f.Path, skipDirs), "")
			case "pyproject.toml":
				inv.add(dir, f, load(root, f.Path, parsePyProject), "")
			case "go.mod":
				inv.add(dir, f, load(root, f.Path, parseGoMod), "")
			default:
				inv.add(dir, f, inv.readNuGet(root, f), "")
			}
		}
		if npm != "" || lock != "" {
			declarations := parsed{}
			if npm != "" {
				declarations = load(root, npm, parseNPM)
				inv.warn(discovery.Manifest{Path: npm, Ecosystem: model.NPM}, declarations.err)
			}
			if lock != "" {
				resolved := load(root, lock, func(data []byte) ([]model.Dependency, error) {
					return applyNPMLock(declarations.deps, data)
				})
				inv.warn(discovery.Manifest{Path: lock, Ecosystem: model.NPM}, resolved.err)
				if resolved.err == nil {
					declarations.deps = resolved.deps
				}
			} else if npm != "" && declarations.err == nil && len(declarations.deps) != 0 {
				inv.applyAlternateNPMLock(root, dir, declarations.deps)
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
	if err := ctx.Err(); err != nil {
		return inv.Inventory, err
	}
	sort.Strings(inv.Warnings)
	slices.SortFunc(inv.Diagnostics, func(a, b model.Diagnostic) int {
		return cmp.Or(cmp.Compare(a.Manifest, b.Manifest), cmp.Compare(a.Ecosystem, b.Ecosystem), cmp.Compare(a.Message, b.Message))
	})
	return inv.Inventory, nil
}

type parseFunc func([]byte) ([]model.Dependency, error)

type parsed struct {
	deps []model.Dependency
	err  error
}

func load(root *os.Root, name string, parse parseFunc) parsed {
	data, err := readManifest(root, name)
	if err != nil {
		return parsed{err: err}
	}
	deps, err := parse(data)
	return parsed{deps: deps, err: err}
}

func readManifest(root *os.Root, name string) ([]byte, error) {
	local := filepath.FromSlash(name)
	info, err := root.Lstat(local)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errUnreadableManifest
	}
	file, err := root.Open(local)
	if err != nil {
		return nil, errUnreadableManifest
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errUnreadableManifest
	}
	data, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil {
		return nil, errUnreadableManifest
	}
	if len(data) > maxManifestBytes {
		return nil, errOversizeManifest
	}
	return data, nil
}

// nearestManifest stops at the first matching path, including an unreadable one.
func nearestManifest(root *os.Root, dir string, names ...string) string {
	for {
		for _, name := range names {
			candidate := path.Join(dir, name)
			if _, err := root.Lstat(filepath.FromSlash(candidate)); !errors.Is(err, os.ErrNotExist) {
				return candidate
			}
		}
		if dir == "." {
			return ""
		}
		dir = path.Dir(dir)
	}
}

type inventoryBuilder struct {
	model.Inventory
	seen       map[model.Diagnostic]bool
	alternates map[string]alternateNPMLock
	central    map[string]centralVersions
}

func (inv *inventoryBuilder) warn(file discovery.Manifest, err error) {
	if err != nil {
		inv.diagnostic(file, parseMessage(err))
	}
}

func (inv *inventoryBuilder) diagnostic(file discovery.Manifest, message string) {
	d := model.Diagnostic{Manifest: file.Path, Ecosystem: file.Ecosystem, Message: message}
	if inv.seen[d] {
		return
	}
	inv.seen[d] = true
	inv.Diagnostics = append(inv.Diagnostics, d)
	inv.Warnings = append(inv.Warnings, fmt.Sprintf("%s manifest %q: %s", d.Ecosystem, d.Manifest, d.Message))
}

func (inv *inventoryBuilder) add(dir string, file discovery.Manifest, p parsed, lock string) {
	inv.warn(file, p.err)
	for _, dep := range p.deps {
		dep.Project, dep.Ecosystem = dir, file.Ecosystem
		if dep.Manifest == "" {
			dep.Manifest = file.Path
		}
		if dep.Resolved != "" && dep.Lockfile == "" {
			dep.Lockfile = lock
		}
		inv.Dependencies = append(inv.Dependencies, dep)
	}
}
