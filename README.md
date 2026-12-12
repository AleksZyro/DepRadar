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

Registry requests use fixed public HTTPS endpoints and send only approved package identities and ordinary HTTP headers. DepRadar does not send manifests, paths, credentials, environment variables, or telemetry. It uses no proxy settings, package-manager configuration, registry credentials, or redirects. DepRadar does not install or update anything or execute project scripts. Discovery skips symlinks and reads through a rooted filesystem handle. Reports can contain local package names and declarations, so review them before sharing. Treat update results as release information. DepRadar does not check for vulnerabilities.

## Supported declarations

| Ecosystem | Supported | Limits |
| --- | --- | --- |
| npm | `package.json` dependencies, development, peer, and optional dependencies. `package-lock.json` v1 with a manifest, v2/v3/v4 including root declarations when standalone. | Direct entries only. Workspaces, aliases, dist-tags, and custom or linked sources cannot be resolved. Lock matching supports common npm ranges and skips stale root declarations. |
| Python | `requirements.txt` with relative `-r` / `--requirement` includes, static PEP 621 `project.dependencies` and `project.optional-dependencies`, and named Poetry dependency tables and groups in `pyproject.toml`. | Include paths stay within the scan root; cycles and repeated files are handled safely. Markers are not evaluated and extras do not expand dependencies. Editable installs, Poetry path, URL, and Git sources, and Python lockfiles are not resolved. Poetry caret and wildcard constraints remain unresolved. |
| Go | Direct `require` clauses in `go.mod`. Replaced requirements are marked unresolved. | Reports the declared requirement. Workspace overrides, minimal version selection, and project exclusions are not evaluated. |
| NuGet | `PackageReference Include` entries with a literal attribute or child `Version`, plus literal centrally managed versions from the nearest `Directory.Packages.props`. `VersionOverride` takes precedence. | MSBuild conditions and properties are not evaluated; conditional references remain unresolved. Central `PackageVersion` entries with conditions or property expressions are skipped. NuGet lockfiles are not resolved. Bare versions are minimums. Use `[1.2.3]` for an exact declaration. |

`CURRENT` is a comparison baseline. The source is a lockfile resolution, an exact declaration, or an explicitly labelled NuGet minimum. Ranges without a supported baseline remain unknown. A lockfile resolution is independent of what is physically installed. The latest stable release can lie outside the declared range and can require changes to the project. DepRadar does not check platform, runtime, or transitive compatibility. npm deprecated versions, fully yanked PyPI releases, Go pseudo-versions and retracted releases, and prereleases are skipped as update targets. NuGet uses the public search index. Epoch, revision, and other changes with ambiguous severity use **Update available**.

`--concurrency` limits concurrent registry requests (default 8). `--timeout` sets the deadline for each HTTP attempt (default 5s). Requests are deduplicated by ecosystem and normalized package name during each scan. Temporary errors have bounded retries, and a long rate-limit window marks affected lookups unavailable so other ecosystems can continue. Manifests and registry responses are limited to 32 MiB each.

## Output and exit codes

Use `--format table|csv|json|markdown`. CSV uses RFC 4180 escaping and includes manifest and lockfile provenance. `--only-outdated` hides rows without a known update and preserves the full-scan totals. **Checked** counts dependency rows with an attempted registry lookup, including rows served from the per-scan cache. An unreadable or malformed manifest produces a warning while other projects continue. Table color supports `--color auto|always|never`. A non-empty `NO_COLOR` suppresses ANSI color.

Table and Markdown rows show the manifest path and, when the baseline comes from an npm lockfile, the lockfile path. Both paths are relative to the scan root.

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

