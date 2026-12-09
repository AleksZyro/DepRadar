# DepRadar 0.1.0

Build a read-only Go CLI that inventories direct dependencies from npm, Python, Go, and NuGet manifests. Scan directories recursively on request and report provenance, update status, and deterministic project and ecosystem totals.

- Parse manifests without executing package tools. Keep exact declarations, ranges, and lockfile resolutions distinct.
- Keep inventory offline by default. Query public registries only for explicitly allowlisted names. Apply deny rules before making requests.
- Compare stable versions using ecosystem rules. Use bounded workers, per-scan deduplication, timeouts, and bounded retries.
- Deliver table, JSON, and Markdown output, documented CI exit codes, and cross-platform tests with local registry fixtures.
- Preserve the existing main history. Integrate the feature through an assigned issue and reviewed CI results on a pull request.
