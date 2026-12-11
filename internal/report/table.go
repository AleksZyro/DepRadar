// Package report renders deterministic, local dependency reports.
package report

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/scanner"
)

var headings = []string{"Project", "Ecosystem", "Package", "Current", "Latest", "Status", "Source", "Declared", "Manifest", "Lockfile", "Detail"}

func table(dst *bytes.Buffer, data scanner.Report, color bool) {
	w := tabwriter.NewWriter(dst, 0, 4, 2, ' ', tabwriter.StripEscape)
	fmt.Fprintln(w, strings.ToUpper(strings.Join(headings, "\t")))
	for _, r := range data.Results {
		row := cells(r)
		if color {
			code := "33"
			if r.Status == model.UpToDate {
				code = "32"
			}
			if r.Status == model.Unavailable {
				code = "31"
			}
			esc := string(tabwriter.Escape)
			row[5] = esc + "\x1b[" + code + "m" + esc + row[5] + esc + "\x1b[0m" + esc
		}
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	w.Flush()
	totals(dst, data, "\n")
	for _, group := range summaries(data) {
		fmt.Fprintf(dst, "\nBy %s\n", group.label)
		fmt.Fprintln(w, "NAME\tFOUND\tCHECKED\tOUTDATED\tUNKNOWN\tUNAVAILABLE")
		for _, row := range group.rows {
			s := row.stats
			fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%d\n", clean(row.name), s.Dependencies, s.Checked, s.Outdated, s.Unknown, s.Unavailable)
		}
		w.Flush()
	}
	for _, warning := range data.Warnings {
		fmt.Fprintf(dst, "Warning: %s\n", clean(warning))
	}
}

func totals(dst *bytes.Buffer, r scanner.Report, newline string) {
	lines := []string{
		fmt.Sprintf("Projects scanned: %d", len(r.Projects)),
		fmt.Sprintf("Dependencies found: %d", r.Stats.Dependencies),
		fmt.Sprintf("Dependencies checked: %d", r.Stats.Checked),
		fmt.Sprintf("Outdated packages: %d", r.Stats.Outdated),
		fmt.Sprintf("Unknown: %d", r.Stats.Unknown),
		fmt.Sprintf("Registry unavailable: %d", r.Stats.Unavailable),
	}
	fmt.Fprintf(dst, "\n%s\n", strings.Join(lines, newline))
}

func cells(r model.Result) []string {
	row := []string{r.Project, string(r.Ecosystem), r.Name, r.Current, r.Latest, statusLabel(r.Status), r.Source, r.Declared, r.Manifest, r.Lockfile, r.Reason}
	for i, value := range row {
		row[i] = clean(value)
		if row[i] == "" {
			row[i] = "-"
		}
	}
	return row
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '�'
		}
		return r
	}, s)
}

func statusLabel(s model.Status) string {
	switch s {
	case model.UpToDate:
		return "Up to date"
	case model.Patch:
		return "Patch update"
	case model.Minor:
		return "Minor update"
	case model.Major:
		return "Major update"
	case model.Update:
		return "Update available"
	case model.Unavailable:
		return "Registry unavailable"
	default:
		return "Unknown / unresolved"
	}
}

type statsRow struct {
	name  string
	stats scanner.Stats
}

type statsGroup struct {
	label string
	rows  []statsRow
}

func summaries(data scanner.Report) []statsGroup {
	groups := []statsGroup{{label: "project"}, {label: "ecosystem"}}
	for _, name := range slices.Sorted(maps.Keys(data.ByProject)) {
		groups[0].rows = append(groups[0].rows, statsRow{name, data.ByProject[name]})
	}
	for _, eco := range slices.Sorted(maps.Keys(data.ByEcosystem)) {
		groups[1].rows = append(groups[1].rows, statsRow{string(eco), data.ByEcosystem[eco]})
	}
	return groups
}
