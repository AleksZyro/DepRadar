package manifest

import (
	"maps"
	"slices"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	pep440 "github.com/aquasecurity/go-pep440-version"
	"github.com/pelletier/go-toml/v2"
)

type poetryGroup struct {
	Dependencies map[string]any `toml:"dependencies"`
}

func parsePyProject(data []byte) ([]model.Dependency, error) {
	var document struct {
		Project struct {
			Dependencies []string            `toml:"dependencies"`
			Optional     map[string][]string `toml:"optional-dependencies"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Dependencies    map[string]any         `toml:"dependencies"`
				DevDependencies map[string]any         `toml:"dev-dependencies"`
				Group           map[string]poetryGroup `toml:"group"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if err := toml.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	declarations := document.Project.Dependencies
	for _, name := range slices.Sorted(maps.Keys(document.Project.Optional)) {
		declarations = append(declarations, document.Project.Optional[name]...)
	}
	poetry := document.Tool.Poetry
	main := parsePoetryDependencies(poetry.Dependencies)
	byName := make(map[string]model.Dependency, len(main))
	for _, d := range main {
		byName[pythonNameKey(d.Name)] = d
	}
	seen := make(map[string]bool)
	var deps []model.Dependency
	for _, raw := range declarations {
		if dep, ok := pythonDependency(raw); ok {
			key := pythonNameKey(dep.Name)
			if seen[key] {
				continue
			}
			seen[key] = true
			if enrichment, ok := byName[key]; ok && enrichment.Skip != "" {
				// An explicit Poetry source also applies to the corresponding PEP 621 name.
				dep.Current, dep.Source, dep.Kind, dep.Skip = "", "", model.Unsupported, enrichment.Skip
			}
			deps = append(deps, dep)
		}
	}
	for _, dep := range main {
		if !seen[pythonNameKey(dep.Name)] {
			seen[pythonNameKey(dep.Name)] = true
			deps = append(deps, dep)
		}
	}
	for _, dep := range parsePoetryDependencies(poetry.DevDependencies) {
		key := pythonNameKey(dep.Name)
		if !seen[key] {
			seen[key] = true
			deps = append(deps, dep)
		}
	}
	for _, group := range slices.Sorted(maps.Keys(poetry.Group)) {
		for _, dep := range parsePoetryDependencies(poetry.Group[group].Dependencies) {
			key := pythonNameKey(dep.Name)
			if !seen[key] {
				seen[key] = true
				deps = append(deps, dep)
			}
		}
	}
	return deps, nil
}

func parsePoetryDependencies(entries map[string]any) []model.Dependency {
	deps := make([]model.Dependency, 0, len(entries))
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if strings.EqualFold(name, "python") {
			continue
		}
		dep := model.Dependency{Name: name, Kind: model.Unsupported, Skip: "unsupported Poetry dependency declaration"}
		spec, ok := poetryVersion(entries[name])
		if !ok {
			deps = append(deps, dep)
			continue
		}
		spec = strings.TrimSpace(spec)
		dep.Declared = spec
		if spec == "" || spec == "*" {
			dep.Kind, dep.Skip = model.Unspecified, ""
		} else if _, err := pep440.Parse(spec); err == nil {
			dep.Kind, dep.Current, dep.Source, dep.Skip = model.Exact, spec, "declared_exact", ""
		} else if ordinary, ok := pythonDependency(name + " " + spec); ok && ordinary.Skip == "" {
			dep = ordinary
		} else if poetryRange(spec) {
			dep.Kind, dep.Skip = model.Range, ""
		}
		if dep.Skip != "" {
			dep.Declared = ""
		}
		deps = append(deps, dep)
	}
	return deps
}

func poetryVersion(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case map[string]any:
		for field := range v {
			switch field {
			case "version", "optional", "extras", "markers", "python", "platform", "allow-prereleases", "develop":
			default:
				return "", false
			}
		}
		if version, found := v["version"]; found {
			s, ok := version.(string)
			return s, ok
		}
		return "", true
	default:
		return "", false
	}
}

func poetryRange(spec string) bool {
	if spec[0] == '^' || spec[0] == '~' {
		_, err := pep440.Parse(strings.TrimSpace(spec[1:]))
		return err == nil
	}
	if prefix, ok := strings.CutSuffix(spec, ".*"); ok {
		_, err := pep440.Parse(prefix)
		return err == nil
	}
	return false
}
