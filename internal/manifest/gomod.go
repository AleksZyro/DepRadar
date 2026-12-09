package manifest

import (
	"github.com/AleksZyro/DepRadar/internal/model"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func parseGoMod(data []byte) ([]model.Dependency, error) {
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return nil, err
	}
	replaced := make(map[module.Version]bool, len(file.Replace))
	for _, replacement := range file.Replace {
		replaced[replacement.Old] = true
	}
	var deps []model.Dependency
	for _, req := range file.Require {
		if req.Indirect {
			continue
		}
		v := req.Mod
		d := model.Dependency{Name: v.Path, Declared: v.Version, Kind: model.Exact,
			Current: v.Version, Source: "declared_exact"}
		if replaced[v] || replaced[module.Version{Path: v.Path}] {
			d.Current, d.Source, d.Skip = "", "", "Go requirement has a replacement"
		}
		deps = append(deps, d)
	}
	return deps, nil
}
