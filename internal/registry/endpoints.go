package registry

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
)

type Endpoints map[model.Ecosystem]string

func ParseEndpoints(overrides []string) (Endpoints, error) {
	endpoints := make(Endpoints, len(overrides))
	for _, override := range overrides {
		name, raw, found := strings.Cut(override, "=")
		eco := model.Ecosystem(name)
		if !found {
			return nil, errors.New("--registry expects ecosystem=base-url")
		}
		switch eco {
		case model.NPM, model.Python, model.Go, model.NuGet:
		default:
			return nil, errors.New("--registry ecosystem must be npm, python, go, or nuget")
		}
		if _, duplicate := endpoints[eco]; duplicate {
			return nil, fmt.Errorf("duplicate --registry override for %s", eco)
		}
		base, err := endpointBase(raw)
		if err != nil {
			return nil, fmt.Errorf("--registry %s: %w", eco, err)
		}
		endpoints[eco] = base
	}
	return endpoints, nil
}

func endpointBase(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, `?#\%`) {
		return "", errors.New("expected an absolute base URL without credentials, escapes, query or fragment")
	}
	if u.Scheme != "https" {
		ip, err := netip.ParseAddr(u.Hostname())
		if u.Scheme != "http" || err != nil || !ip.Unmap().IsLoopback() {
			return "", errors.New("use HTTPS, or HTTP with a literal loopback IP address for local tests")
		}
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", errors.New("invalid endpoint port")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return "", errors.New("invalid endpoint port")
		}
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path != "" && path.Clean(u.Path) != u.Path {
		return "", errors.New("endpoint path must be canonical")
	}
	return u.String(), nil
}

func (e Endpoints) base(eco model.Ecosystem, fallback string) string {
	if base := e[eco]; base != "" {
		return base
	}
	return fallback
}
