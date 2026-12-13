package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/scanner"
)

func Write(out io.Writer, data scanner.Report, format string, color, onlyOutdated bool) error {
	if onlyOutdated {
		filtered := make([]model.Result, 0, data.Stats.Outdated)
		for _, r := range data.Results {
			if r.Status.Outdated() {
				filtered = append(filtered, r)
			}
		}
		data.Results = filtered
	}
	var buf bytes.Buffer
	switch format {
	case "table":
		table(&buf, data, color)
	case "csv":
		return writeCSV(out, data)
	case "json":
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(data)
	case "markdown":
		markdown(&buf, data)
	case "sarif":
		return writeSARIF(out, data)
	default:
		return fmt.Errorf("unsupported report format %q", format)
	}
	_, err := buf.WriteTo(out)
	return err
}

func markdown(dst *bytes.Buffer, data scanner.Report) {
	fmt.Fprintln(dst, "# DepRadar report")
	totals(dst, data, "  \n")
	fmt.Fprintf(dst, "\n| %s |\n", strings.Join(headings, " | "))
	fmt.Fprintln(dst, "|"+strings.Repeat(" --- |", len(headings)))
	for _, r := range data.Results {
		row := cells(r)
		for i, value := range row {
			row[i] = escape(value)
		}
		fmt.Fprintf(dst, "| %s |\n", strings.Join(row, " | "))
	}
	for _, group := range summaries(data) {
		fmt.Fprintf(dst, "\n## By %s\n\n", group.label)
		fmt.Fprintln(dst, "| Name | Found | Checked | Outdated | Unknown | Unavailable |")
		fmt.Fprintln(dst, "| --- | ---: | ---: | ---: | ---: | ---: |")
		for _, row := range group.rows {
			s := row.stats
			fmt.Fprintf(dst, "| %s | %d | %d | %d | %d | %d |\n", escape(row.name), s.Dependencies, s.Checked, s.Outdated, s.Unknown, s.Unavailable)
		}
	}
	if len(data.Warnings) > 0 {
		fmt.Fprintln(dst, "\n## Warnings")
		fmt.Fprintln(dst)
		for _, warning := range data.Warnings {
			fmt.Fprintln(dst, "- "+escape(warning))
		}
	}
}

func escape(value string) string {
	var escaped strings.Builder
	for _, r := range clean(value) {
		if strings.ContainsRune("\\|\x60*_[]!<>~&", r) {
			escaped.WriteByte('\\')
		}
		escaped.WriteRune(r)
	}
	return escaped.String()
}
