// Package discovery locates supported regular manifest files inside a scan root.
package discovery

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
)

type Manifest struct {
	Path      string
	Ecosystem model.Ecosystem
}

func ecosystem(name string) model.Ecosystem {
	switch name {
	case "package.json", "package-lock.json":
		return model.NPM
	case "requirements.txt", "pyproject.toml":
		return model.Python
	case "go.mod":
		return model.Go
	default:
		if strings.EqualFold(path.Ext(name), ".csproj") {
			return model.NuGet
		}
	}
	return ""
}

// Open accepts an explicitly chosen directory, rejecting a symlink at the root.
func Open(dir string) (*os.Root, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scan path must be a directory: %q", dir)
	}
	return os.OpenRoot(abs)
}

func Find(ctx context.Context, root fs.FS, recursive bool, skipDirs ...string) ([]Manifest, []string, error) {
	var manifests []Manifest
	var warnings []string
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if name == "." {
				return walkErr
			}
			warnings = append(warnings, fmt.Sprintf("cannot inspect %q", name))
			return nil
		}
		if entry.IsDir() {
			if name != "." && (!recursive || excluded(entry.Name()) || slices.Contains(skipDirs, name)) {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			if eco := ecosystem(entry.Name()); eco != "" {
				manifests = append(manifests, Manifest{Path: name, Ecosystem: eco})
			}
		}
		return nil
	})
	return manifests, warnings, err
}
