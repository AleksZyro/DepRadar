package registry

import (
	"context"
	"net/url"
)

type pypi struct{ source }

func (p pypi) Releases(ctx context.Context, name string) ([]string, error) {
	var metadata struct {
		Releases map[string][]struct {
			Yanked bool `json:"yanked"`
		} `json:"releases"`
	}
	if err := p.json(ctx, "/pypi/"+url.PathEscape(name)+"/json", "application/json", &metadata); err != nil {
		return nil, err
	}
	releases := make([]string, 0, len(metadata.Releases))
	for version, files := range metadata.Releases {
		for _, file := range files {
			if !file.Yanked {
				releases = append(releases, version)
				break
			}
		}
	}
	return releases, nil
}
