package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
)

func scanFixtures(t *testing.T, rootDir string, ecosystem model.Ecosystem, files map[string]string, skipDirs ...string) model.Inventory {
	t.Helper()
	for file, body := range files {
		fixture(t, rootDir, file, body)
	}
	root, err := discovery.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inv, err := Inventory(t.Context(), root, true, ecosystem, skipDirs...)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func byDependencyName(inv model.Inventory) map[string]model.Dependency {
	deps := make(map[string]model.Dependency)
	for _, dep := range inv.Dependencies {
		deps[dep.Name] = dep
	}
	return deps
}

func TestRequirementsIncludesStayInsideScanRoot(t *testing.T) {
	parent := t.TempDir()
	fixture(t, parent, "outside.txt", "escape==1")
	dir := filepath.Join(parent, "root")
	inv := scanFixtures(t, dir, model.Python, map[string]string{
		"requirements.txt": `first==1
-r sub/nested.txt
--requirement=sub/nested.txt
-r https://example.invalid/remote.txt
-r ../outside.txt
-r /tmp/other.txt
-r skipped/private.txt
-r .git/private.txt
-r missing.txt
-r not-a-file
`,
		"sub/nested.txt":      "included==2\n-r ../requirements.txt\n-r '../quoted list.txt'",
		"quoted list.txt":     "quoted==3",
		"skipped/private.txt": "skip-me==7",
		".git/private.txt":    "hidden==7",
		"not-a-file/child":    "not-a-manifest",
	}, "skipped")
	deps := byDependencyName(inv)
	if len(inv.Dependencies) != 3 || deps["included"].Manifest != "sub/nested.txt" || deps["quoted"].Manifest != "quoted list.txt" || deps["first"].Project != "." {
		t.Fatalf("unexpected requirements: %+v", inv.Dependencies)
	}
	warnings := strings.Join(inv.Warnings, "\n")
	for _, want := range []string{"circular", "unsupported requirements include", `"missing.txt"`, `"not-a-file"`} {
		if !strings.Contains(warnings, want) {
			t.Errorf("missing %q in warnings: %s", want, warnings)
		}
	}
	if strings.Contains(warnings, "example.invalid") || strings.Contains(warnings, "outside.txt") {
		t.Fatalf("diagnostic exposed an unsupported reference: %s", warnings)
	}
}

func TestRequirementsDoNotFollowSymlinkIncludes(t *testing.T) {
	parent := t.TempDir()
	fixture(t, parent, "outside/child.txt", "escape==1")
	dir := filepath.Join(parent, "root")
	fixture(t, dir, "requirements.txt", "-r linked/child.txt\n-r linked-file.txt\nincluded==2")
	if err := os.Symlink(filepath.Join(parent, "outside"), filepath.Join(dir, "linked")); err != nil {
		t.Skipf("cannot create a directory symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(parent, "outside", "child.txt"), filepath.Join(dir, "linked-file.txt")); err != nil {
		t.Skipf("cannot create a file symlink: %v", err)
	}
	inv := scanFixtures(t, dir, model.Python, nil)
	if len(inv.Dependencies) != 1 || inv.Dependencies[0].Name != "included" || len(inv.Diagnostics) != 2 {
		t.Fatalf("unexpected symlink handling: %+v", inv)
	}
}

func TestRequirementsConstraintsOnlySetCompatibleDirectBaselines(t *testing.T) {
	inv := scanFixtures(t, t.TempDir(), model.Python, map[string]string{
		"requirements.txt": `-r nested/pkgs.txt
-c nested/pins.txt
already==1
mismatch>=3
conflict
conditional
unpinned
`,
		"nested/pkgs.txt": "some_pkg>=1,<2\nexact==3\n",
		"nested/pins.txt": `-c common.txt
Some-Pkg==1.4
already==1.0
exact==3.0
mismatch==2
conflict==1
conditional==3; python_version >= '3.9'
unpinned>=1
only-a-constraint==2
`,
		"nested/common.txt": "conflict==2\n",
	})
	deps := byDependencyName(inv)
	if len(deps) != 7 || deps["some_pkg"].Current != "1.4" || deps["some_pkg"].Source != "constraint" || deps["some_pkg"].Declared != ">=1,<2" ||
		deps["already"].Source != "declared_exact" || deps["exact"].Current != "3" {
		t.Fatalf("unexpected constraints: %+v", inv.Dependencies)
	}
	for _, name := range []string{"mismatch", "conflict", "conditional", "unpinned"} {
		d := deps[name]
		if d.Current != "" || d.Skip == "" {
			t.Errorf("constraint for %s should be unresolved: %+v", name, d)
		}
	}
	if len(inv.Diagnostics) < 4 {
		t.Fatalf("constraint problems lack diagnostics: %+v", inv.Diagnostics)
	}
}

func TestPoetryReadsStaticDependenciesWithoutUsingSourceOverrides(t *testing.T) {
	inv := scanFixtures(t, t.TempDir(), model.Python, map[string]string{
		"pyproject.toml": `[project]
dependencies = ["standard>=1", "private==1"]
[tool.poetry.dependencies]
python = "^3.11"
standard = ">=1"
private = { version = "1", source = "internal" }
plain = "1.2.3"
careted = "^2.0"
versions = [{version = "^1"}, {version = "^2"}]
[tool.poetry.dev-dependencies]
legacy = "~2.0"
[tool.poetry.group.test.dependencies]
fixture = { version = "3.0", extras = ["cli"] }
local = {path = "../private"}
`,
	})
	deps := byDependencyName(inv)
	if len(inv.Dependencies) != 8 || deps["plain"].Current != "1.2.3" || deps["fixture"].Current != "3.0" ||
		deps["careted"].Kind != model.Range || deps["legacy"].Kind != model.Range || deps["standard"].Declared != ">=1" {
		t.Fatalf("unexpected Poetry dependencies: %+v (diagnostics: %+v)", inv.Dependencies, inv.Diagnostics)
	}
	for _, name := range []string{"private", "local", "versions"} {
		if d := deps[name]; d.Skip == "" || d.Current != "" || strings.Contains(d.Declared, "private") {
			t.Errorf("Poetry source for %s was not rejected: %+v", name, d)
		}
	}
}
