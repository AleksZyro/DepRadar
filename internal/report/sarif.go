package report

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"

	"github.com/AleksZyro/DepRadar/internal/scanner"
)

const updateRule = "depradar/dependency-update"

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name  string      `json:"name"`
	Rules []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string    `json:"id"`
	ShortDescription sarifText `json:"shortDescription"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifResult struct {
	RuleID     string            `json:"ruleId"`
	Level      string            `json:"level"`
	Message    sarifText         `json:"message"`
	Locations  []sarifLocation   `json:"locations"`
	Properties map[string]string `json:"properties"`
}

type sarifLocation struct {
	Physical sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	Artifact sarifArtifact `json:"artifactLocation"`
}

type sarifArtifact struct {
	URI string `json:"uri"`
}

func writeSARIF(out io.Writer, data scanner.Report) error {
	run := sarifRun{
		Tool: sarifTool{Driver: sarifDriver{Name: "DepRadar", Rules: []sarifRule{{
			ID: updateRule, ShortDescription: sarifText{Text: "Dependency update available"},
		}}}},
		Results: make([]sarifResult, 0),
	}
	for _, r := range data.Results {
		if !r.Status.Outdated() {
			continue
		}
		manifest := (&url.URL{Path: r.Manifest}).String()
		run.Results = append(run.Results, sarifResult{
			RuleID: updateRule,
			Level:  "note",
			Message: sarifText{Text: fmt.Sprintf("%s has an update from %s to %s.",
				r.Name, r.Current, r.Latest)},
			Locations: []sarifLocation{{Physical: sarifPhysicalLocation{Artifact: sarifArtifact{URI: manifest}}}},
			Properties: map[string]string{
				"project": r.Project, "ecosystem": string(r.Ecosystem), "package": r.Name,
				"current": r.Current, "latest": r.Latest, "status": string(r.Status),
			},
		})
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(sarifLog{
		Schema:  "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json",
		Version: "2.1.0", Runs: []sarifRun{run},
	})
}
