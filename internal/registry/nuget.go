package registry

import (
	"context"
	"net/url"
	"strings"
)

type nuget struct{ source }

func (p nuget) Releases(ctx context.Context, name string) ([]string, error) {
	query := url.Values{
		"q": {"packageid:" + name}, "prerelease": {"false"}, "semVerLevel": {"2.0.0"}, "take": {"20"},
	}
	var metadata struct {
		Data []struct {
			ID       string `json:"id"`
			Version  string `json:"version"`
			Versions []struct {
				Version string `json:"version"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := p.json(ctx, "/query?"+query.Encode(), "application/json", &metadata); err != nil {
		return nil, err
	}
	for _, pkg := range metadata.Data {
		if strings.EqualFold(pkg.ID, name) {
			releases := []string{pkg.Version}
			for _, release := range pkg.Versions {
				releases = append(releases, release.Version)
			}
			return releases, nil
		}
	}
	return nil, ErrNotFound
}
