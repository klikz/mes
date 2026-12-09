package reports

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

type xstyles struct {
	title, head, text, num, pct, dur, tm, total, totalNum, totalDur, totalPct int
}

func makeStyles(f *excelize.File) (xstyles, error) {
	var s xstyles
	var err error
	mk := func(st *excelize.Style) int {
		if err != nil {
			return 0
		}
		var id int
		id, err = f.NewStyle(st)
		return id
	}
	border := []excelize.Border{{Type: "bottom", Color: "#CBD5E1", Style: 1}}
	s.title = mk(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
	s.head = mk(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E2E8F0"}, Pattern: 1}, Alignment: &excelize.Alignment{Vertical: "center", WrapText: true}, Border: border})
	s.text = mk(&excelize.Style{})
	s.num = mk(&excelize.Style{NumFmt: 3})
	s.pct = mk(&excelize.Style{CustomNumFmt: strPtr(`0.0"%"`)})
	s.dur = mk(&excelize.Style{CustomNumFmt: strPtr(`[h]:mm:ss`)})
	s.tm = mk(&excelize.Style{CustomNumFmt: strPtr(`dd.mm.yyyy hh:mm`)})
	bold := &excelize.Font{Bold: true}
	top := []excelize.Border{{Type: "top", Color: "#64748B", Style: 1}}
	s.total = mk(&excelize.Style{Font: bold, Border: top})
	s.totalNum = mk(&excelize.Style{Font: bold, NumFmt: 3, Border: top})
	s.totalDur = mk(&excelize.Style{Font: bold, CustomNumFmt: strPtr(`[h]:mm:ss`), Border: top})
	s.totalPct = mk(&excelize.Style{Font: bold, CustomNumFmt: strPtr(`0.0"%"`), Border: top})
	return s, err
}

func strPtr(s string) *string { return &s }

// naive vaqtni mahalliy soat bilan Excel uchun "oddiy" vaqtga aylantiradi.
func naive(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

func sheetName(f *excelize.File, base string, used map[string]bool) string {
	n := strings.NewReplacer("/", "-", "\\", "-", "?", "", "*", "", "[", "(", "]", ")", ":", "-").Replace(base)
	if utf8.RuneCountInString(n) > 28 {
		n = string([]rune(n)[:28])
	}
	if n == "" {
		n = "Varaq"
	}
	cand, i := n, 2
	for used[strings.ToLower(cand)] {
		cand = fmt.Sprintf("%s %d", n, i)
		i++
	}
	used[strings.ToLower(cand)] = true
	return cand
}

// WriteXLSX hisobotni (asosiy jadval alohida varaqda, qo'shimcha jadvallar o'z varaqlarida) Excel faylga yozadi.
func (s *Service) WriteXLSX(rep *Report, w io.Writer) error {
	f := excelize.NewFile()
	st, err := makeStyles(f)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	first := sheetName(f, rep.Title, used)
	if err := f.SetSheetName("Sheet1", first); err != nil {
		return err
	}
	s.writeTable(f, first, rep, rep.Table, st, true)
	for _, t := range rep.Tables {
		name := sheetName(f, t.Title, used)
		if _, err := f.NewSheet(name); err != nil {
			return err
		}
		s.writeTable(f, name, rep, t, st, false)
	}
	return f.Write(w)
}

func (s *Service) writeTable(f *excelize.File, sheet string, rep *Report, t Table, st xstyles, main bool) {
	cell := func(c, r int) string { n, _ := excelize.CoordinatesToCellName(c, r); return n }
	row := 1
	_ = f.SetCellValue(sheet, cell(1, row), t.Title)
	_ = f.SetCellStyle(sheet, cell(1, row), cell(1, row), st.title)
	row++
	_ = f.SetCellValue(sheet, cell(1, row), strings.TrimSpace(s.Org+" · "+rep.Period))
	row++
	_ = f.SetCellValue(sheet, cell(1, row), "Tuzilgan: "+rep.Generated.In(s.Loc).Format("02.01.2006 15:04"))
	row++
	if main && rep.Note != "" {
		_ = f.SetCellValue(sheet, cell(1, row), rep.Note)
		row++
	}
	row++

	// ko'rinadigan ustunlar ("id" ustuni Excelga chiqmaydi)
	var cols []int
	for i, c := range t.Columns {
		if c.Type != "id" {
			cols = append(cols, i)
		}
	}
	headRow := row
	for ci, i := range cols {
		_ = f.SetCellValue(sheet, cell(ci+1, row), t.Columns[i].Label)
		_ = f.SetCellStyle(sheet, cell(ci+1, row), cell(ci+1, row), st.head)
	}
	row++
	widths := make([]int, len(cols))
	for ci, i := range cols {
		widths[ci] = utf8.RuneCountInString(t.Columns[i].Label) + 2
	}
	put := func(r int, data []any, total bool) {
		for ci, i := range cols {
			if i >= len(data) || data[i] == nil {
				if total {
					_ = f.SetCellStyle(sheet, cell(ci+1, r), cell(ci+1, r), st.total)
				}
				continue
			}
			v, ctype := data[i], t.Columns[i].Type
			c := cell(ci+1, r)
			style := st.text
			switch ctype {
			case "int":
				style = st.num
			case "pct":
				style = st.pct
			case "dur":
				if n, ok := toFloat(v); ok {
					v, style = n/86400, st.dur
				}
			case "time":
				if tv, ok := v.(time.Time); ok {
					v, style = naive(tv, s.Loc), st.tm
				}
			}
			if total {
				switch style {
				case st.num:
					style = st.totalNum
				case st.pct:
					style = st.totalPct
				case st.dur:
					style = st.totalDur
				default:
					style = st.total
				}
			}
			_ = f.SetCellValue(sheet, c, v)
			_ = f.SetCellStyle(sheet, c, c, style)
			if l := widthOf(data[i], ctype); l > widths[ci] {
				widths[ci] = l
			}
		}
	}
	for _, r := range t.Rows {
		put(row, r, false)
		row++
	}
	if len(t.Totals) > 0 {
		put(row, t.Totals, true)
	}
	for ci, w := range widths {
		if w > 50 {
			w = 50
		}
		name, _ := excelize.ColumnNumberToName(ci + 1)
		_ = f.SetColWidth(sheet, name, name, float64(w)+1)
	}
	if len(cols) > 0 {
		_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: headRow, TopLeftCell: cell(1, headRow+1), ActivePane: "bottomLeft"})
	}
}

func widthOf(v any, ctype string) int {
	switch ctype {
	case "time":
		return 17
	case "dur":
		return 10
	case "pct", "int":
		return 10
	}
	return utf8.RuneCountInString(fmt.Sprint(v)) + 1
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case float64:
		return n, true
	case int32:
		return float64(n), true
	}
	return 0, false
}
