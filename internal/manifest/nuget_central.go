package manifest

import (
	"encoding/xml"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
)

type nugetProps struct {
	PropertyGroups []struct {
		Condition string `xml:"Condition,attr"`
		Manage    string `xml:"ManagePackageVersionsCentrally"`
	} `xml:"PropertyGroup"`
	ItemGroups []struct {
		Condition string `xml:"Condition,attr"`
		Packages  []struct {
			Include   string `xml:"Include,attr"`
			Update    string `xml:"Update,attr"`
			Version   string `xml:"Version,attr"`
			Value     string `xml:"Version"`
			Condition string `xml:"Condition,attr"`
		} `xml:"PackageVersion"`
	} `xml:"ItemGroup"`
}

func parseNuGetCentral(data []byte) (map[string]string, error) {
	var props nugetProps
	if err := xml.Unmarshal(data, &props); err != nil {
		return nil, err
	}
	enabled := false
	for _, group := range props.PropertyGroups {
		if group.Condition == "" && strings.EqualFold(strings.TrimSpace(group.Manage), "true") {
			enabled = true
		}
	}
	versions := make(map[string]string)
	ambiguous := make(map[string]bool)
	if !enabled {
		return versions, nil
	}
	for _, group := range props.ItemGroups {
		if group.Condition != "" {
			continue
		}
		for _, pkg := range group.Packages {
			name := strings.TrimSpace(pkg.Include)
			if name == "" {
				name = strings.TrimSpace(pkg.Update)
			}
			version := strings.TrimSpace(pkg.Version)
			if version == "" {
				version = strings.TrimSpace(pkg.Value)
			}
			if name == "" || version == "" || pkg.Condition != "" || strings.ContainsAny(version, "$@%") {
				continue
			}
			key := strings.ToLower(name)
			if ambiguous[key] {
				continue
			}
			if _, exists := versions[key]; exists {
				delete(versions, key)
				ambiguous[key] = true
				continue
			}
			versions[key] = version
		}
	}
	return versions, nil
}

func applyNuGetCentral(deps []model.Dependency, versions map[string]string) []model.Dependency {
	for i := range deps {
		if deps[i].Kind != model.Unsupported || deps[i].Declared != "" ||
			(deps[i].Skip != "" && deps[i].Skip != "NuGet version is managed elsewhere or evaluated by MSBuild") {
			continue
		}
		version, ok := versions[strings.ToLower(deps[i].Name)]
		if !ok {
			continue
		}
		deps[i].Declared = version
		deps[i].Kind = model.Range
		if strings.HasPrefix(version, "[") && strings.HasSuffix(version, "]") && !strings.Contains(version, ",") {
			deps[i].Kind = model.Exact
			deps[i].Current = strings.TrimSpace(version[1 : len(version)-1])
			deps[i].Source = "declared_exact"
		} else if !strings.ContainsAny(version, "*[(),]") {
			deps[i].Current = version
			deps[i].Source = "declared_minimum"
		}
		deps[i].Skip = ""
	}
	return deps
}
