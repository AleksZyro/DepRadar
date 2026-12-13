package manifest

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	"go.yaml.in/yaml/v3"
)

type pnpmDeclaration struct {
	Specifier string `yaml:"specifier"`
	Version   string `yaml:"version"`
}

type pnpmLock struct {
	Version   string `yaml:"lockfileVersion"`
	Importers map[string]struct {
		Dependencies map[string]pnpmDeclaration `yaml:"dependencies"`
		Dev          map[string]pnpmDeclaration `yaml:"devDependencies"`
		Optional     map[string]pnpmDeclaration `yaml:"optionalDependencies"`
	} `yaml:"importers"`
	Packages map[string]struct {
		Resolution struct {
			Tarball   string `yaml:"tarball"`
			Type      string `yaml:"type"`
			Directory string `yaml:"directory"`
			Repo      string `yaml:"repo"`
			Commit    string `yaml:"commit"`
		} `yaml:"resolution"`
	} `yaml:"packages"`
}

func parsePNPMLock(data []byte) (pnpmLock, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var lock pnpmLock
	for range 2 {
		var document pnpmLock
		err := decoder.Decode(&document)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return pnpmLock{}, err
		}
		if document.Version != "9.0" {
			return pnpmLock{}, errUnsupportedLock
		}
		lock = document
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) || lock.Importers == nil {
		return pnpmLock{}, errUnsupportedLock
	}
	return lock, nil
}

func (lock pnpmLock) lookup(importer string, d model.Dependency) lockedNPMVersion {
	project, ok := lock.Importers[importer]
	if !ok {
		return lockedNPMVersion{}
	}
	var match pnpmDeclaration
	found := false
	for _, group := range []map[string]pnpmDeclaration{project.Dependencies, project.Dev, project.Optional} {
		if entry, ok := group[d.Name]; ok && strings.TrimSpace(entry.Specifier) == d.Declared {
			if found && match != entry {
				return lockedNPMVersion{ambiguous: true}
			}
			match, found = entry, true
		}
	}
	version, peerSuffix, hasPeerSuffix := strings.Cut(match.Version, "(")
	if hasPeerSuffix && !strings.HasSuffix(peerSuffix, ")") {
		return lockedNPMVersion{}
	}
	if _, err := npmVersion(version); err != nil {
		return lockedNPMVersion{private: strings.Contains(match.Version, ":")}
	}
	resolution := lock.Packages[d.Name+"@"+version].Resolution
	private := resolution.Type != "" || resolution.Directory != "" || resolution.Repo != "" || resolution.Commit != "" || !publicTarball(resolution.Tarball)
	return lockedNPMVersion{version: version, private: private}
}
