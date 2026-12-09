package manifest

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	semver "github.com/Masterminds/semver/v3"
)

type npmManifest struct {
	Dependencies map[string]string `json:"dependencies"`
	Dev          map[string]string `json:"devDependencies"`
	Peer         map[string]string `json:"peerDependencies"`
	Optional     map[string]string `json:"optionalDependencies"`
}

func parseNPM(data []byte) ([]model.Dependency, error) {
	var m *npmManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errInvalidManifest
	}
	return m.dependencies(), nil
}

func npmVersion(s string) (*semver.Version, error) {
	return semver.StrictNewVersion(strings.TrimPrefix(strings.TrimSpace(s), "v"))
}

func (m npmManifest) dependencies() []model.Dependency {
	merged := make(map[string]string)
	for _, group := range []map[string]string{m.Peer, m.Dev, m.Dependencies, m.Optional} {
		for name, spec := range group {
			merged[name] = strings.TrimSpace(spec)
		}
	}
	names := make([]string, 0, len(merged))
	for name := range merged {
		names = append(names, name)
	}
	sort.Strings(names)
	deps := make([]model.Dependency, 0, len(names))
	for _, name := range names {
		spec := merged[name]
		d := model.Dependency{Name: name, Declared: spec, Kind: model.Range}
		if _, err := npmVersion(spec); err == nil {
			d.Kind, d.Current, d.Source = model.Exact, spec, "declared_exact"
		} else if _, err := semver.NewConstraint(spec); err != nil {
			d.Kind, d.Skip = model.Unsupported, "unsupported npm dependency reference"
		}
		deps = append(deps, d)
	}
	return deps
}
