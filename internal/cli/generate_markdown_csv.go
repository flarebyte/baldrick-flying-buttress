// purpose: Renders file-backed CSV as Markdown tables or raw blocks.
// responsibilities: apply deterministic row filters and escape table cells
package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"sort"
	"strings"

	"github.com/flarebyte/baldrick-flying-buttress/internal/ordering"
	"github.com/flarebyte/baldrick-flying-buttress/internal/safety"
)

func renderFileCSV(ctx context.Context, data []byte, args noteArgs) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := safety.CheckCSVFileSize(len(data)); err != nil {
		return "", err
	}
	if args.formatCSV == "" {
		args.formatCSV = "table"
	}
	if args.formatCSV != "table" && args.formatCSV != "raw" {
		return "", fmt.Errorf("unsupported format-csv: %s", args.formatCSV)
	}
	reader := csv.NewReader(bytes.NewReader(data))
	rows, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("parse csv: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	sourceHeader := make([]string, len(rows[0]))
	copy(sourceHeader, rows[0])
	sortedHeader := ordering.Strings(append([]string(nil), sourceHeader...))
	indexByColumn := make(map[string]int, len(sourceHeader))
	for i, name := range sourceHeader {
		if _, exists := indexByColumn[name]; exists {
			continue
		}
		indexByColumn[name] = i
	}
	includeChecks := make([]csvFilterCheck, 0, len(args.includes))
	excludeChecks := make([]csvFilterCheck, 0, len(args.excludes))
	includeImpossible := false
	for _, filter := range args.includes {
		i, ok := indexByColumn[filter.column]
		if !ok {
			includeImpossible = true
			break
		}
		includeChecks = append(includeChecks, csvFilterCheck{index: i, value: filter.value})
	}
	for _, filter := range args.excludes {
		i, ok := indexByColumn[filter.column]
		if !ok {
			continue
		}
		excludeChecks = append(excludeChecks, csvFilterCheck{index: i, value: filter.value})
	}
	filteredRows := make([][]string, 0, len(rows))
	if !includeImpossible {
		for _, row := range rows[1:] {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if !matchesAllFilters(row, includeChecks) || matchesAnyFilter(row, excludeChecks) {
				continue
			}
			filteredRows = append(filteredRows, row)
			if err := safety.CheckCSVRenderedRows(len(filteredRows)); err != nil {
				return "", err
			}
		}
	}
	if args.formatCSV == "raw" {
		return renderRawCSV(sourceHeader, filteredRows)
	}
	var b strings.Builder
	b.WriteString("| ")
	b.WriteString(strings.Join(escapeMarkdownCells(sortedHeader), " | "))
	b.WriteString(" |\n")
	b.WriteString("| ")
	for i := range sortedHeader {
		if i > 0 {
			b.WriteString(" | ")
		}
		b.WriteString("---")
	}
	b.WriteString(" |\n")
	for _, row := range filteredRows {
		values := make([]string, 0, len(sortedHeader))
		for _, col := range sortedHeader {
			values = append(values, escapeMarkdownTableCell(valueAtColumn(row, indexByColumn[col])))
		}
		b.WriteString("| ")
		b.WriteString(strings.Join(values, " | "))
		b.WriteString(" |\n")
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

func escapeMarkdownCells(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		out = append(out, escapeMarkdownTableCell(v))
	}
	return out
}

type csvFilterCheck struct {
	index int
	value string
}

func sortCSVFilters(filters []csvFilter) []csvFilter {
	if len(filters) == 0 {
		return nil
	}
	sorted := append([]csvFilter(nil), filters...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].column == sorted[j].column {
			return sorted[i].value < sorted[j].value
		}
		return sorted[i].column < sorted[j].column
	})
	return sorted
}

func matchesAllFilters(row []string, checks []csvFilterCheck) bool {
	for _, check := range checks {
		if check.index >= len(row) || row[check.index] != check.value {
			return false
		}
	}
	return true
}

func matchesAnyFilter(row []string, checks []csvFilterCheck) bool {
	for _, check := range checks {
		if check.index < len(row) && row[check.index] == check.value {
			return true
		}
	}
	return false
}

func valueAtColumn(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return row[index]
}

func escapeMarkdownTableCell(input string) string {
	normalized := strings.ReplaceAll(input, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.ReplaceAll(normalized, "|", "\\|")
	return strings.ReplaceAll(normalized, "\n", "<br/>")
}

func renderRawCSV(header []string, rows [][]string) (string, error) {
	var b strings.Builder
	b.WriteString("```csv\n")
	writer := csv.NewWriter(&b)
	if err := writer.Write(header); err != nil {
		return "", fmt.Errorf("render raw csv header: %w", err)
	}
	for _, row := range rows {
		normalized := make([]string, len(header))
		copy(normalized, row)
		if err := writer.Write(normalized); err != nil {
			return "", fmt.Errorf("render raw csv row: %w", err)
		}
	}
	writer.Flush()
	if writer.Error() != nil {
		return "", fmt.Errorf("render raw csv flush: %w", writer.Error())
	}
	b.WriteString("```")
	return b.String(), nil
}
