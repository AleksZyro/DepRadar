package registry

import (
	"context"
	"net/url"
)

type npm struct{ source }

func (p npm) Releases(ctx context.Context, name string) ([]string, error) {
	var metadata struct {
		Versions map[string]struct {
			Deprecated string `json:"deprecated"`
		} `json:"versions"`
	}
	if err := p.json(ctx, "/"+url.PathEscape(name), "application/vnd.npm.install-v1+json", &metadata); err != nil {
		return nil, err
	}
	releases := make([]string, 0, len(metadata.Versions))
	for version, data := range metadata.Versions {
		if data.Deprecated == "" {
			releases = append(releases, version)
		}
	}
	return releases, nil
}
