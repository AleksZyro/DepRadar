package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/registry"
	"github.com/AleksZyro/DepRadar/internal/scanner"
)

type registryFunc func(context.Context, string) ([]string, error)

func (f registryFunc) Releases(ctx context.Context, name string) ([]string, error) {
	return f(ctx, name)
}

func TestScan(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"a/requirements.txt": "Foo_Bar==1.0.0\nprivate-pkg==1.0.0\nmissing==1.0.0\nunavailable==1.0.0\nother>=1.0\n",
		"b/requirements.txt": "foo-bar==1.1.0\n",
	}
	for path, data := range cases {
		writeScanFixture(t, dir, path, data)
	}
	var mu sync.Mutex
	calls := map[string]int{}
	providers := func(time.Duration, registry.Endpoints) registry.Sources {
		return registry.Sources{model.Python: registryFunc(func(_ context.Context, name string) ([]string, error) {
			mu.Lock()
			calls[name]++
			mu.Unlock()
			switch name {
			case "missing":
				return nil, registry.ErrNotFound
			case "unavailable":
				return nil, errors.New("mock temporary error")
			}
			return []string{"1.2.0", "2.0rc1"}, nil
		})}
	}
	args := []string{"scan", dir, "--recursive", "--format=json", "--fail-on=outdated", "--allow-public=python:Foo_Bar",
		"--allow-public=python:private-pkg", "--exclude=python:private-*", "--allow-public=python:missing",
		"--allow-public=python:unavailable", "--allow-public=python:other"}
	var out, stderr bytes.Buffer
	if code := run(t.Context(), args, &out, &stderr, providers); code != 3 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var data scanner.Report
	if err := json.Unmarshal(out.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Projects) != 2 || data.Stats != (scanner.Stats{Dependencies: 6, Checked: 5, Outdated: 2, Unknown: 3, Unavailable: 1}) {
		t.Fatalf("unexpected report: %+v", data)
	}
	if len(calls) != 4 || calls["foo-bar"] != 1 || calls["private-pkg"] != 0 {
		t.Fatalf("unexpected requests: %v", calls)
	}
	first := out.String()
	out.Reset()
	if run(t.Context(), args, &out, &stderr, providers) != 3 || out.String() != first {
		t.Fatal("report is not deterministic")
	}

	out.Reset()
	if run(t.Context(), append(args, "--only-outdated"), &out, &stderr, providers) != 3 {
		t.Fatal("filter changed exit code")
	}
	if err := json.Unmarshal(out.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Results) != 2 || data.Stats.Dependencies != 6 {
		t.Fatalf("unexpected filtered report: %+v", data)
	}

	out.Reset()
	t.Setenv("NO_COLOR", "1")
	if code := run(t.Context(), []string{"scan", dir, "--recursive", "--color=always"}, &out, &stderr, providers); code != 0 {
		t.Fatalf("offline exit %d: %s", code, &stderr)
	}
	if strings.Contains(out.String(), "\x1b") || !strings.Contains(out.String(), "Dependencies checked: 0") || calls["foo-bar"] != 3 {
		t.Fatalf("offline or NO_COLOR failed:\n%s\ncalls: %v", &out, calls)
	}
}

func TestFailOnRegistryUnavailable(t *testing.T) {
	dir := t.TempDir()
	writeScanFixture(t, dir, "requirements.txt", "online==1.0.0\nunavailable==1.0.0\nmissing==1.0.0\n")
	providers := func(time.Duration, registry.Endpoints) registry.Sources {
		return registry.Sources{model.Python: registryFunc(func(_ context.Context, name string) ([]string, error) {
			switch name {
			case "unavailable":
				return nil, errors.New("fixture registry outage")
			case "missing":
				return nil, registry.ErrNotFound
			default:
				return []string{"1.0.0"}, nil
			}
		})}
	}
	tests := []struct {
		name        string
		options     []string
		exit        int
		unavailable int
		rows        int
	}{
		{"outage", []string{"--allow-public=python:unavailable", "--fail-on=registry-unavailable"}, 4, 1, 3},
		{"filtered outage", []string{"--allow-public=python:unavailable", "--fail-on=registry-unavailable", "--only-outdated"}, 4, 1, 0},
		{"default outage", []string{"--allow-public=python:unavailable"}, 0, 1, 3},
		{"outdated mode outage", []string{"--allow-public=python:unavailable", "--fail-on=outdated"}, 0, 1, 3},
		{"success missing and excluded", []string{"--allow-public=python:online", "--allow-public=python:missing", "--allow-public=python:unavailable", "--exclude=python:unavailable", "--fail-on=registry-unavailable"}, 0, 0, 3},
		{"offline", []string{"--fail-on=registry-unavailable"}, 0, 0, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			args := append([]string{"scan", dir, "--format=json"}, tc.options...)
			if code := run(t.Context(), args, &out, &stderr, providers); code != tc.exit {
				t.Fatalf("exit %d, want %d: %s", code, tc.exit, &stderr)
			}
			var report scanner.Report
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if report.Stats.Unavailable != tc.unavailable || report.Stats.Dependencies != 3 || len(report.Results) != tc.rows {
				t.Fatalf("unexpected report: %+v", report)
			}
		})
	}
}

func TestScanSkipDirs(t *testing.T) {
	dir := t.TempDir()
	for _, project := range []string{"", "archive/legacy/nested", "archive/legacy-current", "elsewhere/legacy", "generated output", "node_modules/project"} {
		writeScanFixture(t, dir, filepath.Join(project, "requirements.txt"), "fixture==1.0.0\n")
	}
	for _, tc := range []struct {
		name  string
		flags []string
		want  []string
	}{
		{"default", []string{"--recursive"}, []string{".", "archive/legacy-current", "archive/legacy/nested", "elsewhere/legacy", "generated output"}},
		{"skip subtrees", []string{"--recursive", `--skip-dir=.\archive\legacy\`, "--skip-dir=generated output"}, []string{".", "archive/legacy-current", "elsewhere/legacy"}},
		{"nonrecursive", []string{"--skip-dir=archive/legacy"}, []string{"."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			args := append([]string{"scan", dir, "--format=json"}, tc.flags...)
			if code := Run(t.Context(), args, &out, &stderr); code != 0 {
				t.Fatalf("exit %d: %s", code, &stderr)
			}
			var report scanner.Report
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, project := range report.Projects {
				got = append(got, project.Path)
			}
			if !slices.Equal(got, tc.want) || report.Stats.Dependencies != len(tc.want) {
				t.Fatalf("projects = %v, want %v; stats = %+v", got, tc.want, report.Stats)
			}
		})
	}
}

func TestScanReportPaths(t *testing.T) {
	dir := t.TempDir()
	const first = "a_[locked]/package.json"
	const second = "b_[direct]/package.json"
	const lock = "a_[locked]/package-lock.json"
	const declaration = `{"dependencies":{"react":"1.0.0"}}`
	writeScanFixture(t, dir, first, declaration)
	writeScanFixture(t, dir, second, declaration)
	writeScanFixture(t, dir, lock, `{"lockfileVersion":1,"dependencies":{"react":{"version":"1.0.0"}}}`)

	for _, format := range []string{"table", "markdown", "json", "csv"} {
		t.Run(format, func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := Run(t.Context(), []string{"scan", dir, "--recursive", "--format=" + format}, &out, &stderr); code != 0 {
				t.Fatalf("exit %d: %s", code, &stderr)
			}
			if format == "json" {
				var report scanner.Report
				if err := json.Unmarshal(out.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				if len(report.Results) != 2 || report.Stats.Dependencies != 2 ||
					report.Results[0].Manifest != first || report.Results[0].Lockfile != lock ||
					report.Results[1].Manifest != second || report.Results[1].Lockfile != "" {
					t.Fatalf("unexpected JSON report: %+v", report)
				}
				return
			}
			manifestA, manifestB, lockfile, header := first, second, lock, "MANIFEST"
			if format == "csv" {
				manifestA = `a_[locked]/package.json`
				manifestB = `b_[direct]/package.json`
				lockfile = `a_[locked]/package-lock.json`
				header = "Manifest"
			}
			if format == "markdown" {
				manifestA = `a\_\[locked\]/package.json`
				manifestB = `b\_\[direct\]/package.json`
				lockfile = `a\_\[locked\]/package-lock.json`
				header = "| Manifest | Lockfile |"
			}
			output := out.String()
			at := strings.Index(output, manifestA)
			if at < 0 || strings.Index(output, manifestB) <= at || !strings.Contains(output, lockfile) ||
				!strings.Contains(output, header) || (format != "csv" && !strings.Contains(output, "Dependencies found: 2")) {
				t.Fatalf("unexpected %s report:\n%s", format, output)
			}
		})
	}
}

func writeScanFixture(t *testing.T, dir, name, data string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUsage(t *testing.T) {
	tests := []struct {
		args   []string
		exit   int
		output string
	}{
		{[]string{"version"}, 0, "depradar 0.1.0"},
		{[]string{"scan", "--help"}, 0, "--allow-public"},
		{[]string{"scan", "--concurrency=0"}, 2, "concurrency"},
		{[]string{"scan", "--allow-public=python:*"}, 2, "invalid --allow-public"},
		{[]string{"scan", "--format=xml"}, 2, "unknown report format"},
		{[]string{"scan", "--fail-on=unknown"}, 2, "unknown fail-on mode"},
		{[]string{"scan", "--skip-dir="}, 2, "invalid --skip-dir"},
		{[]string{"scan", "--skip-dir=."}, 2, "invalid --skip-dir"},
		{[]string{"scan", `--skip-dir=C:\projects`}, 2, "invalid --skip-dir"},
		{[]string{"scan", "--skip-dir=/projects"}, 2, "invalid --skip-dir"},
		{[]string{"scan", "--skip-dir=archive/../generated"}, 2, "invalid --skip-dir"},
		{[]string{"scan", filepath.Join(t.TempDir(), "missing")}, 1, "missing"},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := Run(t.Context(), tc.args, &out, &stderr); code != tc.exit || !strings.Contains(out.String()+stderr.String(), tc.output) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &stderr)
			}
		})
	}
}

func TestApprovalFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "public.txt")
	if err := os.WriteFile(path, []byte("\ufeff# Public packages\r\nnpm:react\r\n \r\npython:requests\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readApprovals([]string{"npm:vite"}, []string{path})
	if err != nil || strings.Join(got, ",") != "npm:vite,npm:react,python:requests" {
		t.Fatalf("approved names = %v, error = %v", got, err)
	}
	var out, stderr bytes.Buffer
	if err := os.WriteFile(path, []byte("python:*\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := Run(t.Context(), []string{"scan", dir, "--allow-public-file", path}, &out, &stderr); code != 2 {
		t.Fatalf("invalid approval should be rejected, got %d: %s", code, &stderr)
	}
}
