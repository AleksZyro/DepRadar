package cli

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestScanRegistryOverridePreservesApprovalsFilteringAndExitCodes(t *testing.T) {
	dir := t.TempDir()
	writeScanFixture(t, dir, "requirements.txt", "approved==1.0.0\nsecret==1.0.0\nexcluded==1.0.0\n")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/mirror/pypi/approved/json" {
			t.Errorf("unexpected registry lookup %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"releases":{"1.2.0":[{"yanked":false}]}}`)
	}))
	defer server.Close()
	args := []string{"scan", dir, "--registry=python=" + server.URL + "/mirror/"}
	var out, stderr bytes.Buffer
	if code := Run(t.Context(), args, &out, &stderr); code != 0 || calls.Load() != 0 || stderr.Len() != 0 {
		t.Fatalf("registry override enabled an offline lookup: exit %d, requests %d, stderr %s", code, calls.Load(), &stderr)
	}
	for _, format := range []string{"csv", "sarif"} {
		t.Run(format, func(t *testing.T) {
			var out, stderr bytes.Buffer
			before := calls.Load()
			withApproval := append(append([]string{}, args...), "--format="+format, "--only-outdated", "--fail-on=outdated",
				"--allow-public=python:approved", "--allow-public=python:excluded", "--exclude=python:excluded")
			if code := Run(t.Context(), withApproval, &out, &stderr); code != 3 || calls.Load() != before+1 || stderr.Len() != 0 {
				t.Fatalf("exit %d, requests %d, output %s, stderr %s", code, calls.Load()-before, &out, &stderr)
			}
			if strings.Contains(out.String(), "secret") || strings.Contains(out.String(), "excluded") {
				t.Fatalf("unexpected filtered package: %s", &out)
			}
			if format == "csv" {
				rows, err := csv.NewReader(&out).ReadAll()
				if err != nil || len(rows) != 2 || rows[1][2] != "approved" || rows[1][4] != "1.2.0" {
					t.Fatalf("unexpected report: %v (%v)", rows, err)
				}
			} else if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "requirements.txt") {
				t.Fatalf("unexpected SARIF: %s", &out)
			}
		})
	}
}

func TestInvalidRegistryOverridesFailWithoutPrintingCredentials(t *testing.T) {
	for _, raw := range []string{
		"python=https://name:secret@example.test", "python=http://example.test",
		"npm=file:///root", "other=https://example.test", "nuget=https://example.test/a/../other",
		"go=https://example.test?secret", "go=https://example.test:99999", "go=https://example.test/%2e%2e/other",
	} {
		var out, stderr bytes.Buffer
		if code := Run(t.Context(), []string{"scan", "--registry=" + raw}, &out, &stderr); code != 2 ||
			strings.Contains(stderr.String(), "secret") || out.Len() != 0 {
			t.Errorf("invalid registry config returned exit %d and %q", code, stderr.String())
		}
	}
	var out, stderr bytes.Buffer
	if code := Run(t.Context(), []string{"scan", "--registry=npm=https://first.test", "--registry=npm=https://second.test"}, &out, &stderr); code != 2 {
		t.Fatalf("duplicate override returned %d", code)
	}
}
