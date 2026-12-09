package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
		file := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	calls := map[string]int{}
	providers := func(time.Duration) registry.Sources {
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
