package manifest

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	semver "github.com/Masterminds/semver/v3"
)

type npmLocked struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Resolved string `json:"resolved"`
	Link     bool   `json:"link"`
}

type npmLock struct {
	Version      int                        `json:"lockfileVersion"`
	Packages     map[string]json.RawMessage `json:"packages"`
	Dependencies map[string]npmLocked       `json:"dependencies"`
}

func applyNPMLock(deps []model.Dependency, data []byte) ([]model.Dependency, error) {
	var lock npmLock
	if err := json.Unmarshal(data, &lock); err != nil {
		return deps, err
	}
	var snapshot map[string]string
	switch lock.Version {
	case 1:
		// v1 has no root declarations. Require package.json to identify direct dependencies.
		if deps == nil {
			return nil, errInvalidManifest
		}
	case 2, 3, 4:
		root, err := parseNPM(lock.Packages[""])
		if err != nil {
			return deps, err
		}
		if deps == nil {
			deps = root
		}
		snapshot = make(map[string]string, len(root))
		for _, d := range root {
			snapshot[d.Name] = d.Declared
		}
	default:
		return deps, errInvalidManifest
	}
	for i := range deps {
		d := &deps[i]
		if d.Skip != "" {
			continue
		}
		entry := lock.Dependencies[d.Name]
		if snapshot != nil {
			raw := lock.Packages["node_modules/"+d.Name]
			entry = npmLocked{}
			if len(raw) != 0 && json.Unmarshal(raw, &entry) != nil {
				continue
			}
		}
		if entry.Link || (entry.Name != "" && entry.Name != d.Name) || !publicTarball(entry.Resolved) {
			d.Skip = "lockfile uses a non-public or linked source"
			continue
		}
		if spec, exists := snapshot[d.Name]; snapshot != nil && (!exists || spec != d.Declared) {
			continue
		}
		v, err := npmVersion(entry.Version)
		if err != nil {
			continue
		}
		if d.Kind == model.Exact {
			declared, _ := npmVersion(d.Declared)
			if !v.Equal(declared) {
				continue
			}
		} else if snapshot == nil || v.Prerelease() == "" {
			constraint, err := semver.NewConstraint(d.Declared)
			if err != nil || !constraint.Check(v) {
				continue
			}
		}
		d.Resolved, d.Current, d.Source = entry.Version, entry.Version, "lockfile"
	}
	return deps, nil
}

func publicTarball(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, "registry.npmjs.org") && u.User == nil
}
