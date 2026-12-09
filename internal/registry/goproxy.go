package registry

import (
	"context"
	"strings"

	"golang.org/x/mod/module"
)

type goProxy struct{ source }

func (p goProxy) Releases(ctx context.Context, name string) ([]string, error) {
	escaped, err := module.EscapePath(name)
	if err != nil {
		return nil, ErrNotFound
	}
	data, err := p.client.get(ctx, p.base+"/"+escaped+"/@v/list", "text/plain")
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(data)), nil
}
