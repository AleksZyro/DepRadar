package scanner

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/registry"
	"github.com/AleksZyro/DepRadar/internal/version"
)

type Stats struct {
	Dependencies int `json:"dependencies"`
	Checked      int `json:"checked"`
	Outdated     int `json:"outdated"`
	Unknown      int `json:"unknown"`
	Unavailable  int `json:"registry_unavailable"`
}

type outcome struct {
	latest string
	err    error
}

type Report struct {
	Results     []model.Result            `json:"dependencies"`
	Projects    []model.Project           `json:"projects"`
	Warnings    []string                  `json:"warnings"`
	Diagnostics []model.Diagnostic        `json:"diagnostics"`
	Stats       Stats                     `json:"summary"`
	ByProject   map[string]Stats          `json:"by_project"`
	ByEcosystem map[model.Ecosystem]Stats `json:"by_ecosystem"`
}

func Scan(ctx context.Context, inventory model.Inventory, providers registry.Sources, policy Policy, concurrency int) (Report, error) {
	report := Report{
		Results:     make([]model.Result, len(inventory.Dependencies)),
		Projects:    append([]model.Project{}, inventory.Projects...),
		Warnings:    append([]string{}, inventory.Warnings...),
		Diagnostics: append([]model.Diagnostic{}, inventory.Diagnostics...),
		ByProject:   make(map[string]Stats),
		ByEcosystem: make(map[model.Ecosystem]Stats),
	}
	for _, project := range report.Projects {
		report.ByProject[project.Path] = Stats{}
		for _, eco := range project.Ecosystems {
			report.ByEcosystem[eco] = Stats{}
		}
	}

	// Each normalized key has one cache slot, including missing packages and failures.
	indices := make(map[key]int)
	keys := make([]key, 0)
	resultLookup := make([]int, len(report.Results))
	for i, dep := range inventory.Dependencies {
		resultLookup[i] = -1
		result := model.Result{Dependency: dep, Status: model.Unknown, Reason: dep.Skip}
		name, valid := registry.Name(dep.Ecosystem, dep.Name)
		k := key{dep.Ecosystem, name}
		switch {
		case result.Reason != "":
		case !valid:
			result.Reason = "invalid package name"
		case providers[dep.Ecosystem] == nil:
			result.Reason = "registry provider is not configured"
		default:
			result.Reason = policy.decide(k)
		}
		if result.Reason == "" {
			index, exists := indices[k]
			if !exists {
				index = len(keys)
				indices[k] = index
				keys = append(keys, k)
			}
			resultLookup[i] = index
		}
		report.Results[i] = result
	}
	cache := collect(ctx, providers, keys, max(1, concurrency))
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	for i := range report.Results {
		r := &report.Results[i]
		index := resultLookup[i]
		if index >= 0 {
			apply(r, cache[index])
		}
		report.Stats = tally(report.Stats, *r, index >= 0)
		report.ByProject[r.Project] = tally(report.ByProject[r.Project], *r, index >= 0)
		report.ByEcosystem[r.Ecosystem] = tally(report.ByEcosystem[r.Ecosystem], *r, index >= 0)
	}
	slices.SortStableFunc(report.Results, func(a, b model.Result) int {
		return cmp.Or(strings.Compare(a.Project, b.Project), cmp.Compare(a.Ecosystem, b.Ecosystem),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name),
			strings.Compare(a.Manifest, b.Manifest), strings.Compare(a.Declared, b.Declared))
	})
	return report, nil
}

func collect(ctx context.Context, providers registry.Sources, keys []key, concurrency int) []outcome {
	cache := make([]outcome, len(keys))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(concurrency, len(keys)) {
		workers.Go(func() {
			for i := range jobs {
				k := keys[i]
				releases, err := providers[k.eco].Releases(ctx, k.name)
				cache[i] = outcome{latest: version.LatestStable(k.eco, k.name, releases), err: err}
			}
		})
	}
schedule:
	for i := range keys {
		select {
		case <-ctx.Done():
			break schedule
		case jobs <- i:
		}
	}
	close(jobs)
	workers.Wait()
	return cache
}

func apply(r *model.Result, o outcome) {
	switch {
	case errors.Is(o.err, registry.ErrNotFound):
		r.Reason = o.err.Error()
	case o.err != nil:
		r.Status, r.Reason = model.Unavailable, o.err.Error()
	default:
		r.Latest = o.latest
		r.Status, r.Reason = version.Classify(r.Ecosystem, r.Name, r.Current, r.Latest)
	}
}

func tally(s Stats, r model.Result, checked bool) Stats {
	s.Dependencies++
	if checked {
		s.Checked++
	}
	switch {
	case r.Status.Outdated():
		s.Outdated++
	case r.Status == model.Unknown:
		s.Unknown++
	case r.Status == model.Unavailable:
		s.Unavailable++
	}
	return s
}
