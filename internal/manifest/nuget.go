package manifest

import (
	"encoding/xml"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
)

func parseNuGet(data []byte) ([]model.Dependency, error) {
	var project struct {
		XMLName xml.Name `xml:"Project"`
		Groups  []struct {
			Condition string `xml:"Condition,attr"`
			Packages  []struct {
				Include         string `xml:"Include,attr"`
				Attribute       string `xml:"Version,attr"`
				Element         string `xml:"Version"`
				VersionOverride string `xml:"VersionOverride,attr"`
				OverrideElement string `xml:"VersionOverride"`
				Condition       string `xml:"Condition,attr"`
			} `xml:"PackageReference"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &project); err != nil {
		return nil, err
	}
	var deps []model.Dependency
	for _, group := range project.Groups {
		for _, ref := range group.Packages {
			name := strings.TrimSpace(ref.Include)
			if name == "" {
				continue
			}
			spec := strings.TrimSpace(ref.Attribute)
			if ref.VersionOverride != "" {
				spec = strings.TrimSpace(ref.VersionOverride)
			} else if ref.OverrideElement != "" {
				spec = strings.TrimSpace(ref.OverrideElement)
			}
			if spec == "" {
				spec = strings.TrimSpace(ref.Element)
			}
			d := model.Dependency{Name: name, Declared: spec, Kind: model.Range}
			switch {
			case spec == "" || strings.ContainsAny(spec, "$@%"):
				d.Kind, d.Skip = model.Unsupported, "NuGet version is managed elsewhere or evaluated by MSBuild"
			case strings.HasPrefix(spec, "[") && strings.HasSuffix(spec, "]") && !strings.Contains(spec, ","):
				d.Kind, d.Current, d.Source = model.Exact, strings.TrimSpace(spec[1:len(spec)-1]), "declared_exact"
			case !strings.ContainsAny(spec, "*[(),]"):
				// A bare PackageReference version is an inclusive lower bound.
				d.Current, d.Source = spec, "declared_minimum"
			}
			if group.Condition != "" || ref.Condition != "" {
				d.Kind, d.Current, d.Source = model.Unsupported, "", ""
				d.Skip = "conditional PackageReference depends on evaluated MSBuild properties"
			}
			deps = append(deps, d)
		}
	}
	return deps, nil
}
