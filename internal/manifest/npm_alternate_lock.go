package manifest

import (
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
	semver "github.com/Masterminds/semver/v3"
)

type alternateNPMLock struct {
	pnpm pnpmLock
	yarn yarnLock
	err  error
}

type lockedNPMVersion struct {
	version   string
	private   bool
	ambiguous bool
}

func (inv *inventoryBuilder) applyAlternateNPMLock(root *os.Root, dir string, deps []model.Dependency) {
	name := nearestManifest(root, dir, "pnpm-lock.yaml", "yarn.lock")
	if name == "" {
		return
	}
	lock, cached := inv.alternates[name]
	if !cached {
		var data []byte
		data, lock.err = readManifest(root, name)
		if lock.err == nil {
			switch path.Base(name) {
			case "pnpm-lock.yaml":
				lock.pnpm, lock.err = parsePNPMLock(data)
			case "yarn.lock":
				lock.yarn, lock.err = parseYarnLock(data)
			}
		}
		inv.alternates[name] = lock
	}
	if lock.err != nil {
		inv.warn(discovery.Manifest{Path: name, Ecosystem: model.NPM}, lock.err)
		return
	}
	importer := dir
	if base := path.Dir(name); base != "." {
		importer = strings.TrimPrefix(dir, base+"/")
		if dir == base {
			importer = "."
		}
	}
	for i := range deps {
		d := &deps[i]
		if d.Skip != "" {
			continue
		}
		entry := lock.yarn[d.Name+"@"+d.Declared]
		if lock.pnpm.Importers != nil {
			entry = lock.pnpm.lookup(importer, *d)
		}
		if entry.ambiguous {
			continue
		}
		if entry.private {
			d.Skip = "lockfile uses a non-public or linked source"
			continue
		}
		if !matchesLockedNPMVersion(*d, entry.version) {
			continue
		}
		d.Resolved, d.Current, d.Source, d.Lockfile = entry.version, entry.version, "lockfile", name
	}
}

func matchesLockedNPMVersion(dep model.Dependency, raw string) bool {
	v, err := npmVersion(raw)
	if err != nil {
		return false
	}
	if dep.Kind == model.Exact {
		declared, err := npmVersion(dep.Declared)
		return err == nil && v.Equal(declared)
	}
	constraint, err := semver.NewConstraint(dep.Declared)
	return err == nil && constraint.Check(v)
}

func publicYarnTarball(raw string) bool {
	if publicTarball(raw) {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, "registry.yarnpkg.com") && u.User == nil
}
