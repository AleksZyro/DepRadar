package manifest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/AleksZyro/DepRadar/internal/discovery"
	"github.com/AleksZyro/DepRadar/internal/model"
)

func TestInventory(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"package.json":                  "{\"dependencies\":{\"react\":\"^18.0.0\",\"vite\":\"6.1.0\"}}",
		"package-lock.json":             "{\"lockfileVersion\":3,\"packages\":{\"\":{\"dependencies\":{\"react\":\"^18.0.0\",\"vite\":\"6.1.0\"}},\"node_modules/react\":{\"version\":\"18.2.0\"},\"node_modules/transitive\":{\"version\":\"1.0.0\"}}}",
		"pyproject.toml":                "[project]\ndependencies = [\"requests==2.31.0\"]\n[project.optional-dependencies]\ntest = [\"pytest>=7\", \"demo @ https://private.example/demo.whl\"]\n",
		"other/requirements.txt":        "urllib3==2.2.3 \\\n  --hash=sha256:123\nflask[async]>=2.0; python_version > '3.10'\n--extra-index-url https://private.example/\n",
		"other/go.mod":                  "module example.com/app\n\ngo 1.25\n\nrequire (\n example.com/direct v1.0.0\n example.com/indirect v1.0.0 // indirect\n example.com/local v1.0.0\n)\nreplace example.com/local => ../local\n",
		"other/App.csproj":              "<Project><ItemGroup><PackageReference Include=\"One\" Version=\"1.2\"/><PackageReference Include=\"Two\"><Version>[2.0.0]</Version></PackageReference><PackageReference Include=\"Central\" /></ItemGroup></Project>",
		"broken/requirements.txt":       "trailing \\\n",
		"dist/package.json":             "{\"dependencies\":{\"ignoreme\":\"1.0.0\"}}",
		"node_modules/sub/package.json": "{\"dependencies\":{\"ignoreme\":\"1.0.0\"}}",
	}
	for name, body := range files {
		fixture(t, dir, name, body)
	}
	root, err := discovery.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inv, err := Inventory(context.Background(), root, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Projects) != 3 || len(inv.Dependencies) != 12 || len(inv.Warnings) != 1 {
		t.Fatalf("unexpected inventory: %+v", inv)
	}
	deps := map[string]model.Dependency{}
	for _, d := range inv.Dependencies {
		deps[d.Name] = d
	}
	cases := []struct {
		name, current, source, lock string
		kind                        model.VersionKind
		skip                        bool
	}{
		{"react", "18.2.0", "lockfile", "package-lock.json", model.Range, false},
		{"vite", "6.1.0", "declared_exact", "", model.Exact, false},
		{"requests", "2.31.0", "declared_exact", "", model.Exact, false},
		{"pytest", "", "", "", model.Range, false},
		{"demo", "", "", "", model.Unsupported, true},
		{"urllib3", "2.2.3", "declared_exact", "", model.Exact, false},
		{"flask", "", "", "", model.Range, false},
		{"example.com/direct", "v1.0.0", "declared_exact", "", model.Exact, false},
		{"example.com/local", "", "", "", model.Exact, true},
		{"One", "1.2", "declared_minimum", "", model.Range, false},
		{"Two", "2.0.0", "declared_exact", "", model.Exact, false},
		{"Central", "", "", "", model.Unsupported, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, ok := deps[tc.name]
			if !ok || d.Current != tc.current || d.Source != tc.source || d.Lockfile != tc.lock || d.Kind != tc.kind || (d.Skip != "") != tc.skip {
				t.Errorf("got %+v, want %+v", d, tc)
			}
		})
	}
	only, err := Inventory(context.Background(), root, false, model.Python)
	if err != nil || len(only.Projects) != 1 || len(only.Dependencies) != 3 {
		t.Fatalf("unexpected filtered inventory: %+v (%v)", only, err)
	}
}

func TestSymbolicLinks(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	fixture(t, outside, "requirements.txt", "outside==1")
	if err := os.Symlink(filepath.Join(outside, "requirements.txt"), filepath.Join(dir, "requirements.txt")); err != nil {
		t.Skipf("cannot create file symlink: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	root, err := discovery.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inv, err := Inventory(context.Background(), root, true, "")
	if err != nil || len(inv.Projects) != 0 {
		t.Fatalf("followed a symlink: %+v, %v", inv, err)
	}
	if linked, err := discovery.Open(filepath.Join(dir, "linked")); err == nil {
		linked.Close()
		t.Fatal("opened a symlink as scan root")
	}
}

func fixture(t *testing.T, dir, name, data string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLockVariants(t *testing.T) {
	const v2 = `{"lockfileVersion":2,"packages":{"":{"dependencies":{"react":"^18.0.0"}},"node_modules/react":{"version":"18.4.0"}}}`
	tests := []struct {
		name, manifest, lock, current string
		skip                          bool
	}{
		{"standalone v2", "", v2, "18.4.0", false},
		{"stale v2", `{"dependencies":{"react":"^19.0.0"}}`, v2, "", false},
		{"v1", `{"dependencies":{"react":"^18.0.0"}}`, `{"lockfileVersion":1,"dependencies":{"react":{"version":"18.2.0"}}}`, "18.2.0", false},
		{"private source", `{"dependencies":{"react":"18.2.0"}}`, `{"lockfileVersion":1,"dependencies":{"react":{"version":"18.2.0","resolved":"https://private.example/react"}}}`, "18.2.0", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var deps []model.Dependency
			if tc.manifest != "" {
				var err error
				deps, err = parseNPM([]byte(tc.manifest))
				if err != nil {
					t.Fatal(err)
				}
			}
			got, err := applyNPMLock(deps, []byte(tc.lock))
			if err != nil || len(got) != 1 || got[0].Current != tc.current || (got[0].Skip != "") != tc.skip {
				t.Fatalf("got %+v (%v)", got, err)
			}
		})
	}
}

func TestPoetryDeclarations(t *testing.T) {
	data := []byte(`[tool.poetry.dependencies]
python = "^3.11"
requests = "==2.31.0"
urllib3 = ">=2.0,<3.0"
private = { path = "../private" }

[tool.poetry.group.test.dependencies]
pytest = "==8.0.0"
`)
	deps, err := parsePyProject(data)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]model.Dependency)
	for _, dep := range deps {
		got[dep.Name] = dep
	}
	if len(got) != 4 || got["requests"].Current != "2.31.0" || got["requests"].Kind != model.Exact ||
		got["urllib3"].Kind != model.Range || got["pytest"].Current != "8.0.0" ||
		got["private"].Skip == "" {
		t.Fatalf("unexpected Poetry dependencies: %+v", got)
	}
}

func TestPyProjectDeduplicatesNormalizedNames(t *testing.T) {
	data := []byte(`[project]
dependencies = ["Demo_Pkg==1.2.0"]

[project.optional-dependencies]
test = ["other.pkg==2.0.0"]

[tool.poetry.dependencies]
demo-pkg = "==9.9.9"
other_pkg = "==8.8.8"
poetry_only = "==3.0.0"
`)
	deps, err := parsePyProject(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 3 || deps[0].Current != "1.2.0" || deps[1].Current != "2.0.0" || deps[2].Name != "poetry_only" {
		t.Fatalf("expected one dependency per normalized name with project declarations taking precedence, got %+v", deps)
	}
}

func TestRequirementsIncludesStayWithinRoot(t *testing.T) {
	dir := t.TempDir()
	fixture(t, dir, "app/requirements.txt", "-r nested/base.txt\nmain==1.0.0\n")
	fixture(t, dir, "app/nested/base.txt", "--requirement=../shared.txt\nbase==2.0.0\n")
	fixture(t, dir, "app/shared.txt", "shared==3.0.0\n")
	root, err := discovery.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	got := loadRequirements(root, "app/requirements.txt")
	if got.err != nil || len(got.deps) != 3 {
		t.Fatalf("included dependencies = %+v, error = %v", got.deps, got.err)
	}
	fixture(t, dir, "escape.txt", "outside==1.0.0\n")
	fixture(t, dir, "app/escape.txt", "-r ../../escape.txt\n")
	got = loadRequirements(root, "app/escape.txt")
	if got.err == nil || len(got.deps) != 0 {
		t.Fatalf("escaping include was accepted: %+v", got)
	}
}

func TestNuGetCentralVersions(t *testing.T) {
	data := []byte(`<Project>
<PropertyGroup><ManagePackageVersionsCentrally>true</ManagePackageVersionsCentrally></PropertyGroup>
<ItemGroup><PackageVersion Include="Newtonsoft.Json" Version="[13.0.3]"/><PackageVersion Include="Minimum" Version="2.4.0"/>
<PackageVersion Include="Conditional" Version="1.0.0" Condition="'$(Configuration)' == 'Debug'"/>
<PackageVersion Include="Duplicate" Version="1.0.0"/><PackageVersion Include="Duplicate" Version="2.0.0"/></ItemGroup>
</Project>`)
	versions, err := parseNuGetCentral(data)
	if err != nil {
		t.Fatal(err)
	}
	deps := []model.Dependency{
		{Name: "newtonsoft.json", Kind: model.Unsupported},
		{Name: "Minimum", Kind: model.Unsupported},
		{Name: "Conditional", Kind: model.Unsupported},
		{Name: "Duplicate", Kind: model.Unsupported},
	}
	got := applyNuGetCentral(deps, versions)
	if got[0].Current != "13.0.3" || got[0].Kind != model.Exact || got[0].Source != "declared_exact" ||
		got[1].Current != "2.4.0" || got[1].Kind != model.Range || got[1].Source != "declared_minimum" ||
		got[2].Kind != model.Unsupported || got[3].Kind != model.Unsupported {
		t.Fatalf("unexpected central versions: %+v", got)
	}

	dir := t.TempDir()
	fixture(t, dir, "Directory.Packages.props", `<Project><PropertyGroup><ManagePackageVersionsCentrally>true</ManagePackageVersionsCentrally></PropertyGroup><ItemGroup><PackageVersion Include="Shared" Version="4.5.6"/></ItemGroup></Project>`)
	fixture(t, dir, "app/Directory.Packages.props", `<Project><PropertyGroup><ManagePackageVersionsCentrally>true</ManagePackageVersionsCentrally></PropertyGroup><ItemGroup><PackageVersion Include="Shared" Version="5.0.0"/><PackageVersion Include="Conditional" Version="3.0.0"/></ItemGroup></Project>`)
	fixture(t, dir, "app/App.csproj", `<Project><ItemGroup><PackageReference Include="Shared"/><PackageReference Include="Override" Version="1.0.0" VersionOverride="2.0.0"/><PackageReference Include="ChildOverride"><VersionOverride>4.0.0</VersionOverride></PackageReference></ItemGroup><ItemGroup Condition="'$(Configuration)' == 'Debug'"><PackageReference Include="Conditional"/></ItemGroup></Project>`)
	root, err := discovery.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inv, err := Inventory(context.Background(), root, true, model.NuGet)
	if err != nil || len(inv.Dependencies) != 4 {
		t.Fatalf("unexpected NuGet inventory: %+v (%v)", inv, err)
	}
	byName := map[string]model.Dependency{}
	for _, dep := range inv.Dependencies {
		byName[dep.Name] = dep
	}
	if shared := byName["Shared"]; shared.Current != "5.0.0" || shared.Source != "declared_minimum" {
		t.Errorf("nearest central props not applied: %+v", shared)
	}
	if override := byName["Override"]; override.Current != "2.0.0" {
		t.Errorf("VersionOverride not honoured: %+v", override)
	}
	if override := byName["ChildOverride"]; override.Current != "4.0.0" {
		t.Errorf("child VersionOverride not honoured: %+v", override)
	}
	if conditional := byName["Conditional"]; conditional.Kind != model.Unsupported || conditional.Skip == "" {
		t.Errorf("conditional reference should remain unresolved: %+v", conditional)
	}
}
