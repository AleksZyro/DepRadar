# DepRadar

DepRadar is a read-only Go CLI that inventories dependencies across projects and reports newer stable releases from npm, PyPI, the public Go module proxy, and NuGet. It runs on Windows, Linux, and macOS.

## Install

Build from a cloned repository with Go 1.25 or later:

```sh
go build -o depradar ./cmd/depradar
```

On Windows use `go build -o depradar.exe ./cmd/depradar`. Add the executable's directory to your PATH, or run it from the current directory as `./depradar` or `.\depradar.exe`.

Once the v0.1.0 tag is published, install with `go install github.com/AleksZyro/DepRadar/cmd/depradar@v0.1.0` or download a binary and verify it against `SHA256SUMS` on the [Releases page](https://github.com/AleksZyro/DepRadar/releases).

## Scan projects

```sh
depradar version
depradar scan .
depradar scan ./projects --recursive
depradar scan . --ecosystem python --format json
depradar scan . --format markdown
depradar scan . --format csv > dependencies.csv
depradar scan ./projects --recursive --allow-public python:requests --allow-public npm:vite --only-outdated --fail-on outdated
```

Every directory containing a supported manifest is a project. Reports use paths relative to the scan root and group counts by project and ecosystem. Recursive scans skip dependency, VCS, and build directories, including `.git`, `node_modules`, `.venv`, `vendor`, `bin`, `obj`, `build`, and `dist`. Pass an explicit project directory to scan it directly.

Use repeatable `--skip-dir` options to skip additional directory trees in recursive scans. Each value is an exact, case-sensitive path relative to the scan root. Both `/` and `\` work as separators. Leading `./` and trailing separators are optional. Absolute paths, drive prefixes, `..` segments, and the scan root itself are invalid. The option uses literal paths and does not affect a directory with the same name elsewhere in the tree.

```powershell
depradar scan .\projects --recursive --skip-dir '.\generated output' --skip-dir 'archive\legacy'
```

```text
PROJECT  ECOSYSTEM  PACKAGE   CURRENT  LATEST  STATUS        SOURCE
Example  python     requests  2.31.0   2.32.3  Minor update  declared_exact
PathLab  npm        vite      6.1.0    6.2.0   Minor update  lockfile
```

Illustrative rows with shortened columns. Live results depend on the selected manifests and public registry metadata.

## Registry privacy

An ordinary scan runs offline. Use repeatable `--allow-public ecosystem:package` options for each package name you approve for public lookup. **Those registries learn the approved package names and your network address.** Keep private names off the allowlist. For repeatable scans, explicitly pass --allow-public-file public-packages.txt. Use one ecosystem:package per line. Blank lines and lines starting with # are ignored. File entries and individual approvals are combined. Repeatable `--exclude ecosystem:pattern` rules take precedence. For example, use `--exclude 'npm:@company/*'` to deny that scope, even for a listed name. Exclusions use case-sensitive, slash-aware Go path patterns over normalized names. For Python, use lowercase names with runs of dots, underscores, or hyphens normalized to a single hyphen. NuGet names are lowercase. Quote patterns for your shell.

Registry requests use public HTTPS endpoints by default and send only approved package identities and ordinary HTTP headers. DepRadar does not send manifests, paths, credentials, environment variables, or telemetry. It uses no proxy settings, package-manager configuration, registry credentials, or redirects. DepRadar does not install or update anything or execute project scripts. Discovery skips symlinks and reads through a rooted filesystem handle. Reports can contain local package names and declarations, so review them before sharing. Treat update results as release information. DepRadar does not check for vulnerabilities.

Use repeatable `--registry ecosystem=base-url` options to select a compatible mirror for an ecosystem. The selected endpoint receives all approved lookups for that ecosystem during the scan. Choose only endpoints you trust with those package names. `--allow-public` approvals and `--exclude` rules still apply. Use HTTPS for mirrors or HTTP with a literal loopback IP address for local fixtures. Base URLs can include a path prefix and must omit credentials, query strings, and fragments. Use the API for the relevant ecosystem, such as the PyPI project JSON API or the NuGet search API.

```sh
depradar scan . --allow-public python:requests --registry python=http://127.0.0.1:8080/mirror
```

## Supported declarations

| Ecosystem | Supported | Limits |
| --- | --- | --- |
| npm | `package.json` dependencies, development, peer, and optional dependencies. `package-lock.json` v1 with a manifest and v2–v4 with root declarations. pnpm v9.0 and Yarn Classic v1 lockfile subsets. | Direct entries only. Aliases, dist-tags, and custom or linked sources remain unresolved. Lock matching supports common npm ranges and skips stale or ambiguous declarations. |
| Python | `requirements.txt`, local `-r` includes and `-c` constraints, static PEP 621 dependencies, and static Poetry dependency tables in `pyproject.toml`. | Static named declarations only. The inventory ignores environment markers and inventories the base dependency for names with extras. Editable installs and Python lockfiles are outside the supported subset. |
| Go | Direct `require` clauses in `go.mod`. Replaced requirements are marked unresolved. | Reports the declared requirement. Workspace overrides, minimal version selection, and project exclusions are not evaluated. |
| NuGet | Literal `PackageReference Include` entries and literal versions from the nearest enabled `Directory.Packages.props` inside the scan root. A literal `VersionOverride` takes precedence. | Bare versions are minimums. Use `[1.2.3]` for an exact declaration. Conditional references and ambiguous or computed central declarations remain unresolved. |

`CURRENT` is a comparison baseline. Its source can be a lockfile entry, an exact declaration, a compatible Python constraint pin, a literal central NuGet version, or a NuGet minimum. Ranges without a supported baseline remain unknown. A lockfile resolution is independent of what is physically installed. The latest stable release can lie outside the declared range and can require changes to the project. DepRadar does not check platform, runtime, or transitive compatibility. npm deprecated versions, fully yanked PyPI releases, Go pseudo-versions and retracted releases, and prereleases are skipped as update targets. NuGet uses the public search index by default. Epoch, revision, and other changes with ambiguous severity use **Update available**.

### Lockfile matching

A project-local `package-lock.json` takes precedence. Otherwise DepRadar uses the nearest `pnpm-lock.yaml` or `yarn.lock` within the scan root, preferring pnpm if both are in that directory. pnpm support covers v9.0 importer dependency, dev dependency, and optional dependency entries with an exact matching specifier and a compatible version. The importer path is relative to the lockfile directory. A peer suffix can be stripped from a pnpm version for comparison. Yarn Classic v1 support covers individual and grouped selectors, including quoted and scoped names. The selector must match the manifest's declaration exactly. Yarn 2 and later remain unresolved. Alternate lockfiles need a `package.json` to identify direct dependencies.

### Python files and Poetry

Use `-r` or `--requirement` for local includes and `-c` or `--constraint` for exact pins. Relative paths are based on the file containing the option. Root escapes, excluded folders, symlinks, and cycles are rejected. Nested includes are bounded to 32 levels, 128 file reads and 32 MiB per starting requirements file. Included dependency rows show the file that declared them. Constraint files can include other constraint files with `-c`. They contribute baselines only to matching direct requirements, using normalized package names. An explicit direct pin takes precedence when the pins agree. A conflicting pin, a pin outside the declared range, or an unsupported constraint for that package produces a warning and an unresolved row. Only unconditional, exact constraints without extras are supported.

Poetry support covers `tool.poetry.dependencies`, legacy `tool.poetry.dev-dependencies`, and `tool.poetry.group.<name>.dependencies`. It accepts static version strings, simple version tables, and common ranges including caret and tilde syntax. The main Poetry table supplements PEP 621 without duplicating shared names. Explicit sources, direct URLs, paths, VCS references, and alternative declarations stay unresolved. The Poetry `python` entry describes the interpreter requirement.

`--concurrency` limits concurrent registry requests (default 8). `--timeout` sets the deadline for each HTTP attempt (default 5s). Requests are deduplicated by ecosystem and normalized package name during each scan. Temporary errors have bounded retries, and a long rate-limit window marks affected lookups unavailable so other ecosystems can continue. Manifests and registry responses are limited to 32 MiB each.

## Output and exit codes

Use `--format table|csv|json|markdown|sarif`. `--only-outdated` hides rows without a known update and preserves the full-scan totals. **Checked** counts dependency rows with an attempted registry lookup, including rows served from the per-scan cache. Table color supports `--color auto|always|never`. A non-empty `NO_COLOR` suppresses ANSI color.

Table, Markdown, CSV, and JSON dependency rows show the manifest path and the lockfile path when a lock supplied the baseline. Both paths are relative to the scan root. CSV has a fixed header row, standard escaping, and one row per dependency with the same status labels as the table. JSON keeps the human-readable `warnings` array and adds a `diagnostics` array. Each manifest diagnostic has `manifest`, `ecosystem`, and `message` fields. Malformed or unreadable manifests generate diagnostics while other manifests continue scanning. Diagnostic messages contain safe parser context, such as a line or byte position, when available.

The [v1 JSON Schema](schema/report-v1.json) documents the report. Consumers can store a local copy or pin its raw URL to a release tag or full commit SHA. Empty result lists are arrays and empty grouped summaries are objects. Unavailable optional dependency fields are omitted.

SARIF 2.1.0 emits known dependency updates at the manifest location with a `note` level and the stable `depradar/dependency-update` rule. It includes project, ecosystem, package, current version and latest version properties. Use a reviewed allowlist to produce an artifact for CI:

```sh
depradar scan . --allow-public-file public-packages.txt --format sarif > depradar.sarif
```

Use `--fail-on registry-unavailable` in CI to detect failed approved registry lookups. The requested report is written before the exit status is returned, and `--only-outdated` affects the displayed rows only.

| Code | Meaning |
| --- | --- |
| 0 | Completed, including partial registry failures or parser warnings. |
| 1 | The scan root could not be opened, or another fatal scan or output error occurred. |
| 2 | Invalid subcommand, arguments, or options. |
| 3 | A known update was found with `--fail-on outdated`. Unknown or unavailable rows do not trigger it. |
| 4 | An approved registry lookup was unavailable with `--fail-on registry-unavailable`. Missing packages and skipped lookups do not trigger it. |
| 130 | Interrupted by the user. |

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and [SECURITY.md](SECURITY.md) for private issue reporting.
