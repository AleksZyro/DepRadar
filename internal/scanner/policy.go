// Package scanner coordinates dependency inventory and approved lookups.
package scanner

import (
	"fmt"
	"path"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/registry"
)

type Policy struct {
	allow   map[key]bool
	exclude []string
}

type key struct {
	eco  model.Ecosystem
	name string
}

func NewPolicy(allow, exclude []string) (Policy, error) {
	policy := Policy{allow: make(map[key]bool), exclude: append([]string(nil), exclude...)}
	for _, entry := range allow {
		rawEco, rawName, _ := strings.Cut(entry, ":")
		eco := model.Ecosystem(rawEco)
		name, ok := registry.Name(eco, rawName)
		if !ok {
			return Policy{}, fmt.Errorf("invalid --allow-public value %q: expected ecosystem:package", entry)
		}
		policy.allow[key{eco, name}] = true
	}
	for _, pattern := range exclude {
		eco, name, ok := strings.Cut(pattern, ":")
		_, err := path.Match(name, "")
		switch model.Ecosystem(eco) {
		case model.NPM, model.Python, model.Go, model.NuGet:
		default:
			ok = false
		}
		if !ok || name == "" || err != nil {
			return Policy{}, fmt.Errorf("invalid --exclude value %q: expected ecosystem:pattern", pattern)
		}
	}
	return policy, nil
}

func (p Policy) decide(k key) string {
	for _, pattern := range p.exclude {
		eco, glob, _ := strings.Cut(pattern, ":")
		if eco == string(k.eco) {
			if match, _ := path.Match(glob, k.name); match {
				return "excluded from registry lookups"
			}
		}
	}
	if !p.allow[k] {
		return "public registry lookup not approved"
	}
	return ""
}
