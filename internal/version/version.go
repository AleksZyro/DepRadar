// Package version handles ordering and stability across supported ecosystems.
package version

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	semver "github.com/Masterminds/semver/v3"
	pep440 "github.com/aquasecurity/go-pep440-version"
	"golang.org/x/mod/module"
	gosemver "golang.org/x/mod/semver"
)

type parsed struct {
	eco       model.Ecosystem
	sem       *semver.Version
	pep       pep440.Version
	goVersion string
	revision  uint64
	stable    bool
	core      []string
	epoch     string
}

var nugetVersion = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+){0,3})([-+].*)?$`)

func IsNuGetVersion(raw string) bool {
	_, ok := parse(model.NuGet, "", raw)
	return ok
}

func parse(eco model.Ecosystem, name, raw string) (parsed, bool) {
	p := parsed{eco: eco}
	value := strings.TrimSpace(raw)
	switch eco {
	case model.Python:
		v, err := pep440.Parse(value)
		if err != nil {
			return p, false
		}
		p.pep, p.stable = v, !v.IsPreRelease() && v.Local() == ""
		p.epoch, value, _ = strings.Cut(v.BaseVersion(), "!")
		if value == "" {
			value, p.epoch = p.epoch, "0"
		}
		p.core = strings.Split(value, ".")
	case model.Go:
		if module.CanonicalVersion(value) != value || module.Check(name, value) != nil {
			return p, false
		}
		p.goVersion, p.stable = value, gosemver.Prerelease(value) == ""
		core := strings.TrimPrefix(gosemver.Canonical(value), "v")
		core, _, _ = strings.Cut(core, "-")
		p.core = strings.Split(core, ".")
	case model.NPM, model.NuGet:
		if eco == model.NuGet {
			parts := nugetVersion.FindStringSubmatch(value)
			if parts == nil {
				return p, false
			}
			numbers := [4]uint64{}
			for i, s := range strings.Split(parts[1], ".") {
				n, err := strconv.ParseUint(s, 10, 31)
				if err != nil {
					return p, false
				}
				numbers[i] = n
			}
			p.revision = numbers[3]
			value = fmt.Sprintf("%d.%d.%d%s", numbers[0], numbers[1], numbers[2], strings.ToLower(parts[2]))
		} else {
			value = strings.TrimPrefix(value, "v")
		}
		v, err := semver.StrictNewVersion(value)
		if err != nil {
			return p, false
		}
		p.sem, p.stable = v, v.Prerelease() == ""
		p.core = []string{strconv.FormatUint(v.Major(), 10), strconv.FormatUint(v.Minor(), 10), strconv.FormatUint(v.Patch(), 10)}
	default:
		return p, false
	}
	return p, true
}

func (p parsed) compare(other parsed) int {
	switch p.eco {
	case model.Python:
		return p.pep.Compare(other.pep)
	case model.Go:
		return gosemver.Compare(p.goVersion, other.goVersion)
	case model.NuGet:
		if cmp := cmp.Compare(p.sem.Major(), other.sem.Major()); cmp != 0 {
			return cmp
		}
		if cmp := cmp.Compare(p.sem.Minor(), other.sem.Minor()); cmp != 0 {
			return cmp
		}
		if cmp := cmp.Compare(p.sem.Patch(), other.sem.Patch()); cmp != 0 {
			return cmp
		}
		if cmp := cmp.Compare(p.revision, other.revision); cmp != 0 {
			return cmp
		}
	}
	return p.sem.Compare(other.sem)
}

// LatestStable returns the highest eligible candidate. Equivalent spellings use
// a lexical tie-breaker so registry iteration order cannot change the report.
func LatestStable(eco model.Ecosystem, name string, candidates []string) string {
	var best string
	var bestVersion parsed
	for _, candidate := range candidates {
		v, ok := parse(eco, name, candidate)
		if !ok || !v.stable {
			continue
		}
		if best == "" || v.compare(bestVersion) > 0 || (v.compare(bestVersion) == 0 && candidate < best) {
			best, bestVersion = candidate, v
		}
	}
	return best
}
