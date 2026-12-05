package export

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/tables"
)

var badSheetChars = strings.NewReplacer(":", " ", `\`, " ", "/", " ", "?", " ", "*", " ", "[", "(", "]", ")")

// sheetName makes a valid, unique Excel sheet name (31 characters at most).
func sheetName(title string, used map[string]bool) string {
	name := strings.TrimSpace(badSheetChars.Replace(title))
	if name == "" {
		name = "Sheet"
	}
	for utf8.RuneCountInString(name) > 31 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	base, n := name, 2
	for used[strings.ToLower(name)] {
		suffix := fmt.Sprintf(" %d", n)
		name = base
		for utf8.RuneCountInString(name)+len(suffix) > 31 {
			_, size := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-size]
		}
		name += suffix
		n++
	}
	used[strings.ToLower(name)] = true
	return name
}

type xstyles struct {
	title, label, header, cell, number, rotated, open int
	sev                                               map[string]int
}

func newStyles(f *excelize.File) (xstyles, error) {
	st := xstyles{sev: map[string]int{}}
	border := []excelize.Border{{Type: "bottom", Color: "C4C7C5", Style: 1}}
	var err error
	mk := func(s *excelize.Style) int {
		id, e := f.NewStyle(s)
		if e != nil && err == nil {
			err = e
		}
		return id
	}
	st.title = mk(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 16, Color: "1F1F1F"}})
	st.label = mk(&excelize.Style{Font: &excelize.Font{Color: "444746"}, Alignment: &excelize.Alignment{Vertical: "top"}})
	st.header = mk(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "1F1F1F"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"E8F0FE"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true}, Border: border})
	st.cell = mk(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	st.number = mk(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", Horizontal: "right"}})
	st.rotated = mk(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"E8F0FE"}, Pattern: 1},
		Alignment: &excelize.Alignment{TextRotation: 90, Vertical: "bottom", Horizontal: "center"}, Border: border})
	st.open = mk(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Color: []string{"F9DEDC"}, Pattern: 1}, Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	for sev, c := range map[string][2]string{"high": {"F9DEDC", "8C1D18"}, "medium": {"FFE4B3", "5C3C00"}, "low": {"E8EAED", "3C4043"}, "info": {"D3E3FD", "041E49"}} {
		st.sev[sev] = mk(&excelize.Style{Font: &excelize.Font{Bold: true, Color: c[1]}, Fill: excelize.Fill{Type: "pattern", Color: []string{c[0]}, Pattern: 1}, Alignment: &excelize.Alignment{Vertical: "top"}})
	}
	return st, err
}

// XLSX writes the workbook: a summary, one sheet per table and the security group matrix.
func XLSX(w io.Writer, s *graph.Scan, scope map[string]bool, m Meta) error {
	f := excelize.NewFile()
	defer f.Close()
	st, err := newStyles(f)
	if err != nil {
		return err
	}
	lang := m.Lang
	used := map[string]bool{}
	summarySheet := sheetName(i18n.T(lang, "x.summary"), used)
	if err := f.SetSheetName("Sheet1", summarySheet); err != nil {
		return err
	}

	type built struct {
		sheet string
		table *tables.Table
	}
	var sheets []built
	for _, name := range tables.Names {
		t := tables.Build(s, name, lang, scope)
		sheet := sheetName(t.Title, used)
		if _, err := f.NewSheet(sheet); err != nil {
			return err
		}
		if err := writeTable(f, sheet, t, st, lang); err != nil {
			return err
		}
		sheets = append(sheets, built{sheet, t})
	}
	matrixSheet := sheetName(i18n.T(lang, "x.matrix"), used)
	if _, err := f.NewSheet(matrixSheet); err != nil {
		return err
	}
	if err := writeMatrix(f, matrixSheet, tables.SGMatrix(s, scope), lang, st); err != nil {
		return err
	}

	// summary: what the workbook covers, then a table of contents
	sum := summarize(Subset(s, scope), m)
	sh := summarySheet
	title := m.Project
	if title == "" {
		title = "ArchAnalyser"
	}
	f.SetCellValue(sh, "A1", title)
	f.SetCellStyle(sh, "A1", "A1", st.title)
	rows := [][2]any{
		{i18n.T(lang, "x.scope"), m.scope()},
		{i18n.T(lang, "x.account"), sum.Account},
		{i18n.T(lang, "x.regions"), sum.Regions},
		{i18n.T(lang, "x.scanDate"), sum.ScanDate},
		{i18n.T(lang, "x.resources"), sum.Resources},
		{i18n.T(lang, "x.flows"), sum.Flows},
	}
	for _, sev := range []string{"high", "medium", "low", "info"} {
		rows = append(rows, [2]any{i18n.T(lang, "x.findings") + " · " + i18n.T(lang, "sev."+sev), sum.Findings[sev]})
	}
	rows = append(rows, [2]any{i18n.T(lang, "x.missing"), sum.Missing})
	r := 3
	for _, row := range rows {
		f.SetCellValue(sh, cell(1, r), row[0])
		f.SetCellValue(sh, cell(2, r), row[1])
		f.SetCellStyle(sh, cell(1, r), cell(1, r), st.label)
		r++
	}
	r++
	f.SetCellValue(sh, cell(1, r), i18n.T(lang, "x.contents"))
	f.SetCellStyle(sh, cell(1, r), cell(1, r), st.header)
	f.SetCellStyle(sh, cell(2, r), cell(2, r), st.header)
	r++
	for _, b := range sheets {
		f.SetCellValue(sh, cell(1, r), b.sheet)
		f.SetCellHyperLink(sh, cell(1, r), "'"+b.sheet+"'!A1", "Location")
		f.SetCellValue(sh, cell(2, r), len(b.table.Rows))
		r++
	}
	f.SetCellValue(sh, cell(1, r), matrixSheet)
	f.SetCellHyperLink(sh, cell(1, r), "'"+matrixSheet+"'!A1", "Location")
	r += 2
	f.SetCellValue(sh, cell(1, r), i18n.T(lang, "x.readOnly"))
	f.SetCellValue(sh, cell(1, r+1), sum.Generated)
	f.SetCellStyle(sh, cell(1, r), cell(1, r+1), st.label)
	f.SetColWidth(sh, "A", "A", 42)
	f.SetColWidth(sh, "B", "B", 60)
	f.SetActiveSheet(0)
	f.SetDocProps(&excelize.DocProperties{Title: title, Creator: "ArchAnalyser " + m.Version, Description: m.scope()})
	_, err = f.WriteTo(w)
	return err
}

func cell(col, row int) string {
	name, _ := excelize.CoordinatesToCellName(col, row)
	return name
}

func writeTable(f *excelize.File, sheet string, t *tables.Table, st xstyles, lang string) error {
	header := make([]any, len(t.Columns))
	widths := make([]int, len(t.Columns))
	for i, c := range t.Columns {
		header[i] = c.Label
		widths[i] = utf8.RuneCountInString(c.Label) + 2
	}
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		return err
	}
	last := cell(len(t.Columns), 1)
	f.SetCellStyle(sheet, "A1", last, st.header)
	for r, row := range t.Rows {
		values := make([]any, len(t.Columns))
		for i, c := range t.Columns {
			v := row[c.Key]
			values[i] = v
			if c.Kind == "number" {
				if n, err := strconv.Atoi(v); err == nil {
					values[i] = n
				}
			}
			if c.Kind == "severity" {
				values[i] = i18n.T(lang, "sev."+v)
			}
			for _, line := range strings.Split(v, "\n") {
				if l := utf8.RuneCountInString(line) + 2; l > widths[i] {
					widths[i] = l
				}
			}
		}
		if err := f.SetSheetRow(sheet, cell(1, r+2), &values); err != nil {
			return err
		}
	}
	if len(t.Rows) > 0 {
		f.SetCellStyle(sheet, "A2", cell(len(t.Columns), len(t.Rows)+1), st.cell)
		for i, c := range t.Columns {
			switch c.Kind {
			case "number":
				f.SetCellStyle(sheet, cell(i+1, 2), cell(i+1, len(t.Rows)+1), st.number)
			case "severity":
				for r, row := range t.Rows {
					if id, ok := st.sev[row[c.Key]]; ok {
						f.SetCellStyle(sheet, cell(i+1, r+2), cell(i+1, r+2), id)
					}
				}
			}
		}
	}
	for i, wdt := range widths {
		if wdt > 60 {
			wdt = 60
		}
		if wdt < 8 {
			wdt = 8
		}
		col, _ := excelize.ColumnNumberToName(i + 1)
		f.SetColWidth(sheet, col, col, float64(wdt))
	}
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	return f.AutoFilter(sheet, "A1:"+cell(len(t.Columns), len(t.Rows)+1), nil)
}

func writeMatrix(f *excelize.File, sheet string, mx *tables.Matrix, lang string, st xstyles) error {
	f.SetCellValue(sheet, "A1", i18n.T(lang, "x.sources"))
	f.SetCellStyle(sheet, "A1", "A1", st.header)
	for i, t := range mx.Targets {
		f.SetCellValue(sheet, cell(i+2, 1), t.Name)
	}
	if len(mx.Targets) > 0 {
		f.SetCellStyle(sheet, "B1", cell(len(mx.Targets)+1, 1), st.rotated)
	}
	width := 12
	for i, s := range mx.Sources {
		label := s.Name
		if s.Sub != "" && s.Sub != s.Name {
			label += " (" + s.Sub + ")"
		}
		f.SetCellValue(sheet, cell(1, i+2), label)
		if l := utf8.RuneCountInString(label) + 2; l > width {
			width = l
		}
	}
	for _, c := range mx.Cells {
		at := cell(c.Target+2, c.Source+2)
		f.SetCellValue(sheet, at, strings.Join(c.Ports, "\n"))
		style := st.cell
		if mx.Sources[c.Source].Kind == "internet" {
			style = st.open
		}
		f.SetCellStyle(sheet, at, at, style)
	}
	if width > 70 {
		width = 70
	}
	f.SetColWidth(sheet, "A", "A", float64(width))
	if len(mx.Targets) > 0 {
		last, _ := excelize.ColumnNumberToName(len(mx.Targets) + 1)
		f.SetColWidth(sheet, "B", last, 11)
	}
	f.SetRowHeight(sheet, 1, 160)
	f.SetCellValue(sheet, cell(1, len(mx.Sources)+3), i18n.T(lang, "x.matrixHelp"))
	return f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 1, YSplit: 1, TopLeftCell: "B2", ActivePane: "bottomRight"})
}
