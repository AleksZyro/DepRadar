package registry

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/AleksZyro/DepRadar/internal/model"
	"golang.org/x/mod/module"
)

type Provider interface {
	Releases(context.Context, string) ([]string, error)
}

type Sources map[model.Ecosystem]Provider

type source struct {
	client *client
	base   string
}

var (
	npmName         = regexp.MustCompile(`^(?:@[a-zA-Z0-9_~-][a-zA-Z0-9._~-]*/)?[a-zA-Z0-9_~-][a-zA-Z0-9._~-]*$`)
	packageName     = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	pythonSeparator = regexp.MustCompile(`[-_.]+`)
)

// Name returns the wire identity used for approval and request deduplication.
func Name(eco model.Ecosystem, name string) (string, bool) {
	switch eco {
	case model.NPM:
		return name, len(name) <= 214 && npmName.MatchString(name)
	case model.Python:
		return pythonSeparator.ReplaceAllString(strings.ToLower(name), "-"), len(name) <= 200 && packageName.MatchString(name)
	case model.Go:
		return name, len(name) <= 500 && module.CheckPath(name) == nil
	case model.NuGet:
		return strings.ToLower(name), len(name) <= 100 && packageName.MatchString(name)
	default:
		return "", false
	}
}

func (s source) json(ctx context.Context, suffix, accept string, v any) error {
	data, err := s.client.get(ctx, s.base+suffix, accept)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return errors.New("invalid registry JSON response")
	}
	return nil
}

func Configured(timeout time.Duration, endpoints Endpoints) Sources {
	c := newClient(timeout)
	return Sources{
		model.NPM:    npm{source{c, endpoints.base(model.NPM, "https://registry.npmjs.org")}},
		model.Python: pypi{source{c, endpoints.base(model.Python, "https://pypi.org")}},
		model.Go:     goProxy{source{c, endpoints.base(model.Go, "https://proxy.golang.org")}},
		model.NuGet:  nuget{source{c, endpoints.base(model.NuGet, "https://azuresearch-usnc.nuget.org")}},
	}
}
