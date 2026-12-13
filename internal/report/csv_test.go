package report

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/scanner"
)

func TestCSV(t *testing.T) {
	data := scanner.Report{Results: []model.Result{{Dependency: model.Dependency{Project: "dir,one", Ecosystem: model.Python, Name: "a\"b", Manifest: "requirements.txt", Declared: "==1.0\n# pin"}, Status: model.Patch, Latest: "1.0.1"}}}
	var output bytes.Buffer
	if err := Write(&output, data, "csv", false, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(rows[0]) != 11 || rows[1][0] != "dir,one" || rows[1][2] != "a\"b" || rows[1][5] != "Patch update" || rows[1][7] != "==1.0\n# pin" || rows[1][8] != "requirements.txt" {
		t.Fatalf("unexpected CSV: %#v", rows)
	}

	data.Results[0].Status = model.UpToDate
	output.Reset()
	if err := Write(&output, data, "csv", false, true); err != nil {
		t.Fatal(err)
	}
	rows, err = csv.NewReader(&output).ReadAll()
	if err != nil || len(rows) != 1 {
		t.Fatalf("filter failed: %v %v", rows, err)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestCSVWriteError(t *testing.T) {
	if err := Write(brokenWriter{}, scanner.Report{}, "csv", false, false); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("got %v", err)
	}
}

func TestCSVIncludesLockfileProvenance(t *testing.T) {
	data := scanner.Report{Results: []model.Result{{Dependency: model.Dependency{
		Project: "apps/web", Ecosystem: model.NPM, Name: "react", Current: "18.2.0",
		Resolved: "18.2.0", Source: "lockfile", Manifest: "package.json", Lockfile: "package-lock.json",
	}, Status: model.UpToDate}}}
	var output bytes.Buffer
	if err := Write(&output, data, "csv", false, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][8] != "package.json" || rows[1][9] != "package-lock.json" {
		t.Fatalf("CSV lost provenance: %#v", rows)
	}
}

func TestCSVEmptyReportHasHeaders(t *testing.T) {
	var output bytes.Buffer
	if err := Write(&output, scanner.Report{}, "csv", false, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil || len(rows) != 1 || len(rows[0]) != len(headings) {
		t.Fatalf("empty report CSV = %#v, error = %v", rows, err)
	}
}
