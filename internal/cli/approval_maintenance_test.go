package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestHelpReportsOutputFailure(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}} {
		var stderr bytes.Buffer
		if code := Run(context.Background(), args, closedOutput{}, &stderr); code != 1 || stderr.Len() == 0 {
			t.Fatalf("help %v: exit %d, stderr %q", args, code, stderr.String())
		}
	}
	// Other flags continue to return help on a healthy output stream.
	if code := Run(context.Background(), []string{"help"}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("help exit = %d", code)
	}
}

func TestUnknownHelpTopicsHaveUsageExit(t *testing.T) {
	for _, args := range [][]string{{"help", "unknown"}, {"help", "scan", "extra"}} {
		var out, stderr bytes.Buffer
		code := Run(context.Background(), args, &out, &stderr)
		if code != 2 || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("help %v: code %d, stdout %q, stderr %q", args, code, out.String(), stderr.String())
		}
	}
}

func TestInvalidScanLimitsNameTheFlag(t *testing.T) {
	for _, args := range [][]string{{"--concurrency", "0"}, {"--concurrency", "65"}, {"--timeout", "0s"}, {"--timeout", "61s"}} {
		var stderr bytes.Buffer
		code := Run(context.Background(), append([]string{"scan"}, args...), io.Discard, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), args[0]+" must") {
			t.Fatalf("scan %v: code %d, stderr %q", args, code, stderr.String())
		}
	}
}

func TestApprovalScanReportsTheFailingLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "approvals.txt")
	if err := os.WriteFile(file, []byte("# first line\nnpm:test\n"+strings.Repeat("x", 80<<10)), 0600); err != nil {
		t.Fatal(err)
	}
	names, err := approvalFile(file)
	if names != nil || err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("approvals = %v; error = %v", names, err)
	}
}

func TestScanHelpReturnsFailureWhenOutputIsClosed(t *testing.T) {
	var stderr bytes.Buffer
	if code := Run(context.Background(), []string{"scan", "--help"}, closedOutput{}, &stderr); code != 1 {
		t.Fatal("scan help succeeded despite a closed output stream")
	}
	if !strings.Contains(stderr.String(), "write scan help") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestCancelledScanDoesNotReadInputs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "missing")
	code := Run(ctx, []string{"scan", missing, "--allow-public-file", missing}, io.Discard, &stderr)
	if code != 130 || !strings.Contains(stderr.String(), "context canceled") {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "allow-public-file") {
		t.Fatalf("scan tried to read its approval file: %s", stderr.String())
	}
}

func TestScanDirectoryBeginningWithDash(t *testing.T) {
	var out bytes.Buffer
	parsed, err := parse([]string{"--format", "json", "--", "-project"}, &out)
	if err != nil || parsed.dir != "-project" || parsed.format != "json" {
		t.Fatalf("parse = %+v; error = %v", parsed, err)
	}

	code := Run(context.Background(), []string{"scan", "--help"}, &out, io.Discard)
	if code != 0 || !strings.Contains(out.String(), "directory name that begins with a dash") {
		t.Fatalf("scan help code = %d, stdout = %q", code, out.String())
	}
}
