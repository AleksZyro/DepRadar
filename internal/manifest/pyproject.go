package manifest

import (
	"sort"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/pelletier/go-toml/v2"
)

func parsePyProject(data []byte) ([]model.Dependency, error) {
	var document struct {
		Project struct {
			Dependencies []string            `toml:"dependencies"`
			Optional     map[string][]string `toml:"optional-dependencies"`
		} `toml:"project"`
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
	for _, raw := range declarations {
		if dep, ok := pythonDependency(raw); ok {
			deps = append(deps, dep)
		}
	}
	return deps, nil
}
