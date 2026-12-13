package manifest

import (
	"reflect"
	"strings"
	"testing"

	"github.com/AleksZyro/DepRadar/internal/model"
)

func TestCentralNuGetVersionsUseNearestUnambiguousLiteral(t *testing.T) {
	inv := scanFixtures(t, t.TempDir(), model.NuGet, map[string]string{
		"Directory.Packages.props": `<Project><PropertyGroup><ManagePackageVersionsCentrally>true</ManagePackageVersionsCentrally></PropertyGroup>
<ItemGroup><PackageVersion Include="Inherited" Version="1.2.3"/><PackageVersion Include="Conditional" Version="1.0" Condition="test"/>
<PackageVersion Include="Duplicate" Version="1.0"/><PackageVersion Update="Duplicate" Version="2.0"/>
<PackageVersion Include="Property" Version="$(Value)"/><PackageVersion Include="Override" Version="5.0"/>
<PackageVersion Include="ConditionalRef" Version="6.0"/><PackageVersion Include="Child" Version="7.0"/><PackageVersion Include="NoFallback" Version="7.0"/></ItemGroup></Project>`,
		"src/test/App.csproj": `<Project><ItemGroup><PackageReference Include="inherited"/><PackageReference Include="Conditional"/>
<PackageReference Include="Duplicate"/><PackageReference Include="Property"/>
<PackageReference Include="Override" VersionOverride="9.0"/>
<PackageReference Include="ConditionalRef" Condition="test"/><PackageReference Include="Explicit" Version="[1.0.0]"/></ItemGroup></Project>`,
		"different/Directory.Packages.props": `<Project><PropertyGroup><ManagePackageVersionsCentrally>true</ManagePackageVersionsCentrally></PropertyGroup><ItemGroup><PackageVersion Include="Child"><Version>8.0</Version></PackageVersion></ItemGroup></Project>`,
		"different/App.csproj":               `<Project><ItemGroup><PackageReference Include="Child"/><PackageReference Include="NoFallback"/></ItemGroup></Project>`,
	})
	deps := byDependencyName(inv)
	if deps["inherited"].Current != "1.2.3" || deps["inherited"].Source != "declared_minimum" || deps["Child"].Current != "8.0" ||
		deps["Explicit"].Kind != model.Exact || deps["Override"].Current != "9.0" {
		t.Fatalf("unexpected NuGet results: %+v", deps)
	}
	for _, name := range []string{"Conditional", "Duplicate", "Property", "ConditionalRef", "NoFallback"} {
		if d := deps[name]; d.Skip == "" || d.Current != "" {
			t.Errorf("%s should remain unresolved: %+v", name, d)
		}
	}
}

func TestPNPMLockMatchesOnlyDirectFreshImporterEntries(t *testing.T) {
	inv := scanFixtures(t, t.TempDir(), model.NPM, map[string]string{
		"packages/app/package.json": `{"dependencies":{"foo":"^1.0.0","stale":"^2.0.0","private":"^1.0.0","ambiguous":"^1.0.0","local":"workspace:*"}}`,
		"pnpm-lock.yaml": `lockfileVersion: '9.0'
importers:
  .:
    configDependencies: {}
---
lockfileVersion: '9.0'
importers:
  packages/app:
    dependencies:
      foo: {specifier: ^1.0.0, version: '1.2.3(peer@2.0.0)'}
      stale: {specifier: ^1.0.0, version: 1.2.3}
      private: {specifier: ^1.0.0, version: 1.0.0}
      ambiguous: {specifier: ^1.0.0, version: 1.0.0}
      local: {specifier: 'workspace:*', version: 'link:../local'}
      transitive: {specifier: '*', version: 2.0.0}
    optionalDependencies:
      ambiguous: {specifier: ^1.0.0, version: 1.1.0}
packages:
  private@1.0.0:
    resolution: {tarball: 'https://private.invalid/archive.tgz'}
`,
	})
	deps := byDependencyName(inv)
	if len(inv.Projects) != 1 || len(deps) != 5 || len(inv.Diagnostics) != 0 || deps["foo"].Resolved != "1.2.3" ||
		deps["foo"].Lockfile != "pnpm-lock.yaml" || deps["foo"].Declared != "^1.0.0" {
		t.Fatalf("unexpected pnpm inventory: %+v", inv)
	}
	for _, name := range []string{"stale", "private", "ambiguous", "local"} {
		if d := deps[name]; d.Resolved != "" || d.Current != "" {
			t.Errorf("%s should remain unresolved: %+v", name, d)
		}
	}
	if deps["private"].Skip == "" || deps["local"].Skip == "" {
		t.Fatalf("private or local package can reach registry lookup: %+v", deps)
	}
}

func TestYarnClassicGroupsExactDescriptors(t *testing.T) {
	inv := scanFixtures(t, t.TempDir(), model.NPM, map[string]string{
		"package.json": `{"dependencies":{"foo":"^1","@scope/pkg":"^2.0.0","other":"^3.0.0","duplicate":"^1","private":"^1"}}`,
		"yarn.lock": `# yarn lockfile v1

foo@^1, "foo@~1.2.0":
  version "1.2.3"
  resolved "https://registry.yarnpkg.com/foo/-/foo-1.2.3.tgz#abc"
  dependencies:
    transitive "^9.0.0"

"@scope/pkg@^2.0.0":
  version 2.0.1

other@^2.0.0:
  version 2.9.0

duplicate@^1:
  version 1.0.0
duplicate@^1:
  version 1.1.0

private@^1:
  version 1.0.0
  resolved "https://private.invalid/archive.tgz"
`,
	})
	deps := byDependencyName(inv)
	if len(deps) != 5 || deps["foo"].Resolved != "1.2.3" || deps["foo"].Lockfile != "yarn.lock" || deps["@scope/pkg"].Current != "2.0.1" ||
		deps["other"].Current != "" || deps["duplicate"].Current != "" || deps["private"].Skip == "" {
		t.Fatalf("unexpected Yarn inventory: %+v", inv)
	}
}

func TestUnsupportedLockVersionsDoNotHideManifest(t *testing.T) {
	for _, lock := range []struct{ name, text string }{
		{"yarn.lock", "__metadata:\n  version: 6"},
		{"pnpm-lock.yaml", "lockfileVersion: '6.0'\nimporters: {}"},
	} {
		t.Run(lock.name, func(t *testing.T) {
			inv := scanFixtures(t, t.TempDir(), model.NPM, map[string]string{
				"package.json": `{"dependencies":{"foo":"^1.0.0"}}`, lock.name: lock.text,
			})
			diagnostic := model.Diagnostic{Manifest: lock.name, Ecosystem: model.NPM, Message: "unsupported lockfile version or layout"}
			if len(inv.Dependencies) != 1 || inv.Dependencies[0].Declared != "^1.0.0" || inv.Dependencies[0].Current != "" ||
				!reflect.DeepEqual(inv.Diagnostics, []model.Diagnostic{diagnostic}) {
				t.Fatalf("unexpected unsupported lock result: %+v", inv)
			}
		})
	}
}

func TestManifestDiagnosticsAreDeterministicAndDoNotIncludeSource(t *testing.T) {
	dir := t.TempDir()
	inv := scanFixtures(t, dir, "", map[string]string{
		"Z/package.json":     `{"dependencies":["sensitive"]}`,
		"A/App.csproj":       "<Project>\n<secrettoken></Project>",
		"B/pyproject.toml":   "[project]\ndependencies = [\"sensitive\"",
		"C/requirements.txt": "-r unreadable.txt\nhealthy==1",
		"C/unreadable.txt/a": "not a regular file",
	})
	if len(inv.Diagnostics) != 4 || len(inv.Dependencies) != 1 || inv.Dependencies[0].Name != "healthy" {
		t.Fatalf("unexpected inventory: %+v", inv)
	}
	for i, want := range []struct{ file, message string }{
		{"A/App.csproj", "invalid XML at line"}, {"B/pyproject.toml", "invalid TOML at line"},
		{"C/unreadable.txt", "cannot read a regular manifest file"}, {"Z/package.json", "unexpected JSON value type at byte"},
	} {
		d := inv.Diagnostics[i]
		if d.Manifest != want.file || d.Ecosystem == "" || !strings.HasPrefix(d.Message, want.message) ||
			strings.Contains(d.Message, "secret") || strings.Contains(d.Message, "sensitive") || strings.Contains(d.Message, dir) {
			t.Errorf("unexpected diagnostic %d: %+v", i, d)
		}
	}
	if repeated := scanFixtures(t, dir, "", nil); !reflect.DeepEqual(repeated.Diagnostics, inv.Diagnostics) {
		t.Fatalf("diagnostics changed across identical scans: %+v", repeated.Diagnostics)
	}
}
