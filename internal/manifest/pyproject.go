package manifest

import (
	"regexp"
	"sort"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/pelletier/go-toml/v2"
)

var pythonNameSeparators = regexp.MustCompile(`[-_.]+`)

func parsePyProject(data []byte) ([]model.Dependency, error) {
	var document struct {
		Project struct {
			Dependencies []string            `toml:"dependencies"`
			Optional     map[string][]string `toml:"optional-dependencies"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Dependencies    map[string]any `toml:"dependencies"`
				DevDependencies map[string]any `toml:"dev-dependencies"`
				Group           map[string]struct {
					Dependencies map[string]any `toml:"dependencies"`
				} `toml:"group"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if err := toml.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	groups := make([]string, 0, len(document.Project.Optional))
	for name := range document.Project.Optional {
		groups = append(groups, name)
	}
	sort.Strings(groups)
	declarations := document.Project.Dependencies
	for _, name := range groups {
		declarations = append(declarations, document.Project.Optional[name]...)
	}
	var deps []model.Dependency
	seen := make(map[string]bool)
	add := func(dep model.Dependency) {
		key := pythonNameSeparators.ReplaceAllString(strings.ToLower(dep.Name), "-")
		if !seen[key] {
			seen[key] = true
			deps = append(deps, dep)
		}
	}
	for _, raw := range declarations {
		if dep, ok := pythonDependency(raw); ok {
			add(dep)
		}
	}
	poetry := document.Tool.Poetry
	for _, dep := range parsePoetryDependencies(poetry.Dependencies) {
		add(dep)
	}
	for _, dep := range parsePoetryDependencies(poetry.DevDependencies) {
		add(dep)
	}
	poetryGroups := make([]string, 0, len(poetry.Group))
	for name := range poetry.Group {
		poetryGroups = append(poetryGroups, name)
	}
	sort.Strings(poetryGroups)
	for _, group := range poetryGroups {
		for _, dep := range parsePoetryDependencies(poetry.Group[group].Dependencies) {
			add(dep)
		}
	}
	return deps, nil
}

func parsePoetryDependencies(declarations map[string]any) []model.Dependency {
	names := make([]string, 0, len(declarations))
	for name := range declarations {
		if !strings.EqualFold(name, "python") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	deps := make([]model.Dependency, 0, len(names))
	for _, name := range names {
		dep := model.Dependency{Name: name, Kind: model.Unsupported, Skip: "unsupported Poetry dependency source"}
		value := declarations[name]
		version, ok := value.(string)
		if table, isTable := value.(map[string]any); isTable {
			version, ok = table["version"].(string)
			for key := range table {
				if key != "version" && key != "optional" && key != "develop" {
					ok = false
				}
			}
		}
		if !ok || strings.ContainsAny(version, "^~*xX") {
			deps = append(deps, dep)
			continue
		}
		raw := name + version
		if parsed, valid := pythonDependency(raw); valid {
			deps = append(deps, parsed)
		} else {
			dep.Declared = version
			deps = append(deps, dep)
		}
	}
	return deps
}
