package report

import (
	"encoding/csv"
	"io"

	"github.com/AleksZyro/DepRadar/internal/scanner"
)

func writeCSV(out io.Writer, data scanner.Report) error {
	writer := csv.NewWriter(out)
	if err := writer.Write(headings); err != nil {
		return err
	}
	for _, result := range data.Results {
		row := []string{
			result.Project, string(result.Ecosystem), result.Name, result.Current,
			result.Latest, statusLabel(result.Status), result.Source, result.Declared,
			result.Manifest, result.Lockfile, result.Reason,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}
