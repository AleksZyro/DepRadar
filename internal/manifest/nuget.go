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

type nugetItem struct {
	Include           string       `xml:"Include,attr"`
	Update            string       `xml:"Update,attr"`
	Remove            string       `xml:"Remove,attr"`
	Condition         string       `xml:"Condition,attr"`
	Attribute         string       `xml:"Version,attr"`
	Elements          []nugetValue `xml:"Version"`
	OverrideAttribute string       `xml:"VersionOverride,attr"`
	Overrides         []nugetValue `xml:"VersionOverride"`
}

func (item nugetItem) declaredVersion() string {
	if raw := strings.TrimSpace(item.Attribute); raw != "" {
		return raw
	}
	if len(item.Elements) != 0 {
		return strings.TrimSpace(item.Elements[len(item.Elements)-1].Text)
	}
	return ""
}

type nugetManifest struct {
	XMLName xml.Name `xml:"Project"`
	Groups  []struct {
		Condition string      `xml:"Condition,attr"`
		Packages  []nugetItem `xml:"PackageReference"`
		Versions  []nugetItem `xml:"PackageVersion"`
	} `xml:"ItemGroup"`
	Properties []struct {
		Condition string       `xml:"Condition,attr"`
		Central   []nugetValue `xml:"ManagePackageVersionsCentrally"`
	} `xml:"PropertyGroup"`
	Imports      []struct{} `xml:"Import"`
	ImportGroups []struct{} `xml:"ImportGroup"`
	Choices      []struct{} `xml:"Choose"`
}

func (m nugetManifest) allowsCentral() bool {
	count := 0
	for _, group := range m.Properties {
		for _, setting := range group.Central {
			count++
			if count > 1 || group.Condition != "" || setting.Condition != "" || !strings.EqualFold(strings.TrimSpace(setting.Text), "true") {
				return false
			}
		}
	}
	return true
}

type centralVersions map[string]string

func (inv *inventoryBuilder) readNuGet(root *os.Root, file discovery.Manifest) parsed {
	return load(root, file.Path, func(data []byte) ([]model.Dependency, error) {
		var project nugetManifest
		if err := xml.Unmarshal(data, &project); err != nil {
			return nil, err
		}
		var central centralVersions
		if project.allowsCentral() {
			if name := nearestManifest(root, path.Dir(file.Path), "Directory.Packages.props"); name != "" {
				central = inv.loadCentralVersions(root, name)
			}
		}
		return project.dependencies(central), nil
	})
}

func (inv *inventoryBuilder) loadCentralVersions(root *os.Root, name string) centralVersions {
	if cached, ok := inv.central[name]; ok {
		return cached
	}
	data, err := readManifest(root, name)
	var m nugetManifest
	if err == nil {
		err = xml.Unmarshal(data, &m)
	}
	inv.warn(discovery.Manifest{Path: name, Ecosystem: model.NuGet}, err)
	var values centralVersions
	if err == nil && m.allowsCentral() && len(m.Imports)+len(m.ImportGroups)+len(m.Choices) == 0 {
		values = make(centralVersions)
		for _, group := range m.Groups {
			for _, entry := range group.Versions {
				literal := entry.declaredVersion()
				if group.Condition != "" || entry.Condition != "" || entry.Update != "" || entry.Remove != "" ||
					(len(entry.Elements) != 0 && (len(entry.Elements) != 1 || entry.Attribute != "" || entry.Elements[0].Condition != "")) || !version.IsNuGetVersion(literal) {
					literal = ""
				}
				for _, name := range []string{entry.Include, entry.Update, entry.Remove} {
					if key := strings.ToLower(strings.TrimSpace(name)); key != "" {
						if _, duplicate := values[key]; duplicate {
							values[key] = ""
						} else {
							values[key] = literal
						}
					}
				}
			}
		}
	}
	inv.central[name] = values
	return values
}

func (project nugetManifest) dependencies(central centralVersions) []model.Dependency {
	var deps []model.Dependency
	for _, group := range project.Groups {
		for _, ref := range group.Packages {
			name := strings.TrimSpace(ref.Include)
			if name == "" {
				continue
			}
			spec := ref.declaredVersion()
			d := model.Dependency{Name: name, Declared: spec, Kind: model.Range}
			centralPin := central[strings.ToLower(name)]
			switch {
			case spec == "" && centralPin != "" && group.Condition == "" && ref.Condition == "" &&
				len(ref.Elements) == 0 && ref.OverrideAttribute == "" && len(ref.Overrides) == 0:
				d.Current, d.Source = centralPin, "central_version"
			case spec == "" || strings.ContainsAny(spec, "$@%"):
				d.Kind, d.Skip = model.Unsupported, "NuGet version is managed elsewhere or evaluated by MSBuild"
			case strings.HasPrefix(spec, "[") && strings.HasSuffix(spec, "]") && !strings.Contains(spec, ","):
				d.Kind, d.Current, d.Source = model.Exact, strings.TrimSpace(spec[1:len(spec)-1]), "declared_exact"
			case !strings.ContainsAny(spec, "*[(),]"):
				// A bare PackageReference version is an inclusive lower bound.
				d.Current, d.Source = spec, "declared_minimum"
			}
			deps = append(deps, d)
		}
	}
	return deps
}
