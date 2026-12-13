package manifest

import (
	"encoding/xml"
	"os"
	"path"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/version"
)

type nugetValue struct {
	Condition string `xml:"Condition,attr"`
	Text      string `xml:",chardata"`
}

type nugetProps struct {
	XMLName        xml.Name `xml:"Project"`
	PropertyGroups []struct {
		Condition string       `xml:"Condition,attr"`
		Manage    []nugetValue `xml:"ManagePackageVersionsCentrally"`
	} `xml:"PropertyGroup"`
	ItemGroups []struct {
		Condition string `xml:"Condition,attr"`
		Packages  []struct {
			Include   string       `xml:"Include,attr"`
			Update    string       `xml:"Update,attr"`
			Remove    string       `xml:"Remove,attr"`
			Version   string       `xml:"Version,attr"`
			Values    []nugetValue `xml:"Version"`
			Condition string       `xml:"Condition,attr"`
		} `xml:"PackageVersion"`
	} `xml:"ItemGroup"`
	Imports      []struct{} `xml:"Import"`
	ImportGroups []struct{} `xml:"ImportGroup"`
	Choices      []struct{} `xml:"Choose"`
}

type centralVersions map[string]string

func (inv *inventoryBuilder) readNuGet(root *os.Root, file discovery.Manifest) parsed {
	p := load(root, file.Path, parseNuGet)
	if p.err != nil {
		return p
	}
	props := nearestManifest(root, path.Dir(file.Path), "Directory.Packages.props")
	if props == "" {
		return p
	}
	versions, cached := inv.central[props]
	if !cached {
		data, err := readManifest(root, props)
		if err == nil {
			versions, err = parseNuGetCentral(data)
		}
		inv.warn(discovery.Manifest{Path: props, Ecosystem: model.NuGet}, err)
		inv.central[props] = versions
	}
	p.deps = applyNuGetCentral(p.deps, versions)
	return p
}

func parseNuGetCentral(data []byte) (centralVersions, error) {
	var props nugetProps
	if err := xml.Unmarshal(data, &props); err != nil {
		return nil, err
	}
	if !props.enabled() || len(props.Imports)+len(props.ImportGroups)+len(props.Choices) != 0 {
		return nil, nil
	}
	versions := make(centralVersions)
	for _, group := range props.ItemGroups {
		for _, pkg := range group.Packages {
			literal := strings.TrimSpace(pkg.Version)
			if len(pkg.Values) == 1 && literal == "" && pkg.Values[0].Condition == "" {
				literal = strings.TrimSpace(pkg.Values[0].Text)
			} else if len(pkg.Values) != 0 {
				literal = ""
			}
			if group.Condition != "" || pkg.Condition != "" || pkg.Remove != "" || !literalCentralVersion(literal) {
				literal = ""
			}
			for _, name := range []string{pkg.Include, pkg.Update, pkg.Remove} {
				key := strings.ToLower(strings.TrimSpace(name))
				if key == "" {
					continue
				}
				if _, duplicate := versions[key]; duplicate {
					versions[key] = ""
				} else {
					versions[key] = literal
				}
			}
		}
	}
	return versions, nil
}

func (p nugetProps) enabled() bool {
	count := 0
	for _, group := range p.PropertyGroups {
		for _, setting := range group.Manage {
			count++
			if count > 1 || group.Condition != "" || setting.Condition != "" || !strings.EqualFold(strings.TrimSpace(setting.Text), "true") {
				return false
			}
		}
	}
	return count == 1
}

func literalCentralVersion(raw string) bool {
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		raw = strings.TrimSpace(raw[1 : len(raw)-1])
	}
	return version.IsNuGetVersion(raw)
}

func applyNuGetCentral(deps []model.Dependency, versions centralVersions) []model.Dependency {
	for i := range deps {
		d := &deps[i]
		if d.Kind != model.Unsupported || d.Declared != "" ||
			(d.Skip != "" && d.Skip != "NuGet version is managed elsewhere or evaluated by MSBuild") {
			continue
		}
		pin := versions[strings.ToLower(d.Name)]
		if pin == "" {
			continue
		}
		d.Declared, d.Kind, d.Current, d.Source, d.Skip = pin, model.Range, pin, "declared_minimum", ""
		if strings.HasPrefix(pin, "[") {
			d.Kind, d.Current, d.Source = model.Exact, strings.TrimSpace(pin[1:len(pin)-1]), "declared_exact"
		}
	}
	return deps
}
