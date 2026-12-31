// Package excel imports and exports rectangular text tables in XLSX workbooks.
package excel

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// Table represents one worksheet. The first row contains unique column names.
type Table struct {
	Sheet   string
	Headers []string
	Rows    [][]string
}

func checkHeaders(headers []string) error {
	if len(headers) == 0 || len(headers) > excelize.MaxColumns {
		return fmt.Errorf("excel: expected 1 to %d columns, got %d", excelize.MaxColumns, len(headers))
	}
	seen := make(map[string]int, len(headers))
	for i, name := range headers {
		name = strings.TrimSpace(name)
		if name == "" {
			return fmt.Errorf("excel: blank header in column %d", i+1)
		}
		if col, ok := seen[name]; ok {
			return fmt.Errorf("excel: duplicate header in columns %d and %d", col, i+1)
		}
		seen[name] = i + 1
	}
	return nil
}

// Import reads displayed values from sheet, defaulting to the first sheet.
// Empty rows are skipped and missing trailing cells are padded with empty strings.
func Import(r io.Reader, sheet string) (Table, error) {
	const maxBytes = 32 << 20
	input := &io.LimitedReader{R: r, N: maxBytes + 1}
	// Keep worksheet XML in memory so imports also work in read-only containers.
	book, err := excelize.OpenReader(input, excelize.Options{
		UnzipSizeLimit: 128 << 20, UnzipXMLSizeLimit: 128 << 20,
	})
	if err != nil {
		if input.N == 0 {
			return Table{}, errors.New("excel: workbook exceeds 32 MiB")
		}
		return Table{}, fmt.Errorf("excel: open workbook: %w", err)
	}
	defer book.Close()
	if input.N == 0 {
		return Table{}, errors.New("excel: workbook exceeds 32 MiB")
	}
	if sheet == "" {
		names := book.GetSheetList()
		if len(names) == 0 {
			return Table{}, errors.New("excel: workbook contains no sheets")
		}
		sheet = names[0]
	}
	rows, err := book.Rows(sheet)
	if err != nil {
		return Table{}, err
	}
	defer rows.Close()
	table := Table{Sheet: sheet}
	for n := 1; rows.Next(); n++ {
		cells, err := rows.Columns()
		if err != nil {
			return Table{}, fmt.Errorf("excel: row %d: %w", n, err)
		}
		if n == 1 {
			if err := checkHeaders(cells); err != nil {
				return Table{}, err
			}
			table.Headers = cells
			continue
		}
		if len(cells) == 0 {
			continue
		}
		width := len(table.Headers)
		if len(cells) > width {
			return Table{}, fmt.Errorf("excel: row %d exceeds header width %d", n, width)
		}
		// Bound memory use even for sparse sheets with wide headers.
		if (len(table.Rows)+1)*width > 2_000_000 {
			return Table{}, errors.New("excel: table exceeds 2000000 data cells")
		}
		if len(cells) < width {
			cells = append(cells, make([]string, width-len(cells))...)
		}
		table.Rows = append(table.Rows, cells)
	}
	if err := rows.Error(); err != nil {
		return Table{}, err
	}
	if table.Headers == nil {
		return Table{}, errors.New("excel: missing header row")
	}
	return table, nil
}

// Export writes one XLSX worksheet. Text values are never interpreted as formulas.
func Export(w io.Writer, t Table) error {
	return ExportRows(w, t.Sheet, t.Headers, func(write func([]string) error) error {
		for _, row := range t.Rows {
			if err := write(row); err != nil {
				return err
			}
		}
		return nil
	})
}

// ExportRows writes rows in order without collecting the full table.
// The producer must stop and return any error from write.
func ExportRows(w io.Writer, sheet string, headers []string, produce func(write func([]string) error) error) error {
	if err := checkHeaders(headers); err != nil {
		return err
	}
	book := excelize.NewFile()
	defer book.Close()
	first := book.GetSheetName(0)
	if sheet == "" {
		sheet = first
	} else if sheet != first {
		if err := book.SetSheetName(first, sheet); err != nil {
			return err
		}
	}
	stream, err := book.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	if err := stream.SetColWidth(1, len(headers), 24); err != nil {
		return err
	}
	if err := stream.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	style, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"21566C"}},
	})
	if err != nil {
		return err
	}
	n := 0
	write := func(row []string) error {
		n++
		if n > excelize.TotalRows {
			return errors.New("excel: too many rows")
		}
		if len(row) > len(headers) {
			return fmt.Errorf("excel: row %d exceeds header width %d", n, len(headers))
		}
		values := make([]any, len(row))
		for i, v := range row {
			if !validText(v) {
				return fmt.Errorf("excel: invalid or oversized text at row %d column %d", n, i+1)
			}
			if n == 1 {
				values[i] = excelize.Cell{StyleID: style, Value: v}
			} else if v != "" {
				values[i] = v
			}
		}
		return stream.SetRow("A"+strconv.Itoa(n), values)
	}
	if err := write(headers); err != nil {
		return err
	}
	if err := produce(write); err != nil {
		return err
	}
	if err := stream.Flush(); err != nil {
		return err
	}
	return book.Write(w)
}

// Excelize truncates oversized strings. Reject them before writing any output.
func validText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
		if units > excelize.TotalCellChars {
			return false
		}
	}
	return true
}
