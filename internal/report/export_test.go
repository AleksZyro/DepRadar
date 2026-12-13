package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/scanner"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func reportFixture() scanner.Report {
	return scanner.Report{Results: []model.Result{
		{Dependency: model.Dependency{
			Project: "a & b", Ecosystem: model.NPM, Manifest: "a & b/package.json",
			Name: "example", Declared: "^1.0.0", Kind: model.Range, Current: "1.0.1",
			Source: "lockfile", Resolved: "1.0.1", Lockfile: "a & b/yarn.lock",
		}, Latest: "1.1.0", Status: model.Minor, Reason: "comma, quote \" and\nnewline"},
		{Dependency: model.Dependency{
			Project: "a & b", Ecosystem: model.Python, Manifest: "a & b/requirements.txt",
			Name: "ignored", Kind: model.Unspecified,
		}, Status: model.Unknown},
	}, Stats: scanner.Stats{Dependencies: 2, Outdated: 1}}
}

func TestCSVFiltersAndPreservesData(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, reportFixture(), "csv", true, true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || !reflect.DeepEqual(rows[0], []string{
		"project", "ecosystem", "package", "current", "latest", "status", "current_source", "declared", "manifest", "lockfile", "reason",
	}) || rows[1][5] != "minor_update" || rows[1][10] != "comma, quote \" and\nnewline" {
		t.Fatalf("unexpected CSV: %#v", rows)
	}
}

func TestSARIFReportsOnlyUpdatesWithStableLocations(t *testing.T) {
	for _, data := range []scanner.Report{{}, reportFixture()} {
		var buf, repeated bytes.Buffer
		if err := Write(&buf, data, "sarif", false, false); err != nil {
			t.Fatal(err)
		}
		if err := Write(&repeated, data, "sarif", true, true); err != nil || !bytes.Equal(buf.Bytes(), repeated.Bytes()) {
			t.Fatalf("SARIF must be deterministic: %v", err)
		}
		var log sarifLog
		if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
			t.Fatal(err)
		}
		if log.Version != "2.1.0" || len(log.Runs) != 1 || log.Runs[0].Results == nil || len(log.Runs[0].Results) != data.Stats.Outdated {
			t.Fatalf("unexpected SARIF: %s", buf.String())
		}
		for _, result := range log.Runs[0].Results {
			if result.RuleID != log.Runs[0].Tool.Driver.Rules[0].ID || result.Level != "note" ||
				result.Locations[0].Physical.Artifact.URI != "a%20&%20b/package.json" ||
				result.Properties["current"] != "1.0.1" || result.Properties["latest"] != "1.1.0" {
				t.Fatalf("unexpected SARIF result: %+v", result)
			}
		}
	}
}

func TestPublishedJSONSchemaMatchesReports(t *testing.T) {
	file, err := os.Open("../../schema/report-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	schema, err := jsonschema.UnmarshalJSON(file)
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("report-v1.json", schema); err != nil {
		t.Fatal(err)
	}
	compiled, err := compiler.Compile("report-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, inventory := range []model.Inventory{{}, {
		Projects: []model.Project{{Path: ".", Ecosystems: []model.Ecosystem{model.Python, model.NPM}}},
		Dependencies: []model.Dependency{
			{Project: ".", Ecosystem: model.Python, Manifest: "requirements.txt", Name: "one", Kind: model.Exact, Declared: "==1", Current: "1", Source: "declared_exact"},
			{Project: ".", Ecosystem: model.NPM, Manifest: "package.json", Name: "two", Kind: model.Range},
		},
		Warnings:    []string{"malformed manifest"},
		Diagnostics: []model.Diagnostic{{Manifest: "broken/pyproject.toml", Ecosystem: model.Python, Message: "invalid TOML"}},
	}} {
		r, err := scanner.Scan(t.Context(), inventory, nil, scanner.Policy{}, 1)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := Write(&buf, r, "json", false, false); err != nil {
			t.Fatal(err)
		}
		value, err := jsonschema.UnmarshalJSON(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if err := compiled.Validate(value); err != nil {
			t.Fatal(err)
		}
	}
	if err := compiled.Validate(map[string]any{"warnings": []any{}}); err == nil {
		t.Fatal("schema accepted a report missing required fields")
	}
}
