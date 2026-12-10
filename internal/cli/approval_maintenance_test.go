package cli

import (
	"bytes"
	"context"
	"io"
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
