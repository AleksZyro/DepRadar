package registry

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/version"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type goProxy struct{ source }

func (p goProxy) Releases(ctx context.Context, name string) ([]string, error) {
	escaped, err := module.EscapePath(name)
	if err != nil {
		return nil, ErrNotFound
	}
	base := p.base + "/" + escaped + "/@v/"
	data, err := p.client.get(ctx, base+"list", "text/plain")
	if err != nil {
		return nil, err
	}
	releases := strings.Fields(string(data))
	latest := version.LatestStable(model.Go, name, releases)
	if latest == "" {
		return nil, nil
	}
	// Read retract directives from the highest release, including when it retracts itself.
	escapedVersion, err := module.EscapeVersion(latest)
	if err != nil {
		return nil, errors.New("invalid Go registry version")
	}
	data, err = p.client.get(ctx, base+escapedVersion+".mod", "text/plain")
	if errors.Is(err, ErrNotFound) {
		return nil, errors.New("latest Go module metadata unavailable")
	}
	if err != nil {
		return nil, err
	}
	file, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil || file.Module == nil {
		return nil, errors.New("invalid Go registry module metadata")
	}
	return slices.DeleteFunc(releases, func(v string) bool {
		return slices.ContainsFunc(file.Retract, func(r *modfile.Retract) bool {
			return semver.Compare(v, r.Low) >= 0 && semver.Compare(v, r.High) <= 0
		})
	}), nil
}
