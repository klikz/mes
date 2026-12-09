package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const (
	sheetPlan     = "Reja"
	sheetFact     = "Fakt"
	sheetSettings = "Sozlamalar"
	planFirstCol  = 3 // A: prefiks, B: model
	planFirstRow  = 3 // 1-qator: sana, 2-qator: smena raqami
)

func maxShiftCount(days []dayDTO) int {
	n := 2
	for _, d := range days {
		if len(d.Shifts) > n {
			n = len(d.Shifts)
		}
	}
	return n
}

func yesNo(b bool) string {
	if b {
		return "ha"
	}
	return "yo'q"
}

func parseYesNo(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ha", "1", "yes", "true", "+", "x":
		return true, true
	case "yo'q", "yoq", "0", "no", "false", "-", "":
		return false, true
	}
	return false, false
}

func writePlanSheet(f *excelize.File, sheet string, data *planMonthData, shifts int, value func(it planItemDTO) int) {
	_, _ = f.NewSheet(sheet)
	_ = f.SetCellValue(sheet, "A1", "Prefiks")
	_ = f.SetCellValue(sheet, "B1", "Model")
	col := planFirstCol
	type key struct {
		date string
		no   int
	}
	colOf := map[key]int{}
	for _, d := range data.Days {
		for no := 1; no <= shifts; no++ {
			_ = f.SetCellValue(sheet, cellName(col, 1), d.Date)
			_ = f.SetCellValue(sheet, cellName(col, 2), no)
			colOf[key{d.Date, no}] = col
			col++
		}
	}
	rowOf := map[int64]int{}
	for i, p := range data.Products {
		r := planFirstRow + i
		rowOf[p.ID] = r
		_ = f.SetCellValue(sheet, cellName(1, r), p.Prefix)
		_ = f.SetCellValue(sheet, cellName(2, r), p.Name)
	}
	for _, it := range data.Items {
		c, ok1 := colOf[key{it.Date, it.ShiftNo}]
		r, ok2 := rowOf[it.ProductID]
		if ok1 && ok2 {
			_ = f.SetCellValue(sheet, cellName(c, r), value(it))
		}
	}
	boldHeader(f, sheet, col-1)
	_ = f.SetColWidth(sheet, "A", "A", 14)
	_ = f.SetColWidth(sheet, "B", "B", 28)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 2, YSplit: 2, TopLeftCell: "C3", ActivePane: "bottomRight"})
}

func (s *Server) planExport(c *gin.Context) {
	lineID, ok := queryInt(c, "line_id")
	if !ok {
		return
	}
	first, last, ok := s.parseMonth(c.Query("month"))
	if !ok {
		badRequest(c, "Oy formati YYYY-MM bo'lishi kerak")
		return
	}
	ctx := c.Request.Context()
	if ex, err := s.lineExists(ctx, lineID); err != nil {
		s.internal(c, err)
		return
	} else if !ex {
		fail(c, http.StatusNotFound, "Liniya topilmadi")
		return
	}
	data, err := s.loadPlanMonth(ctx, lineID, first, last)
	if err != nil {
		s.internal(c, err)
		return
	}
	shifts := maxShiftCount(data.Days)
	f := excelize.NewFile()
	writePlanSheet(f, sheetPlan, data, shifts, func(it planItemDTO) int { return it.PlannedQty })
	if c.Query("facts") == "1" {
		writePlanSheet(f, sheetFact, data, shifts, func(it planItemDTO) int { return it.Fact })
	}
	_, _ = f.NewSheet(sheetSettings)
	_ = f.SetCellValue(sheetSettings, "A1", "Prefiks")
	_ = f.SetCellValue(sheetSettings, "B1", "Model")
	_ = f.SetCellValue(sheetSettings, "C1", "Oshib ketishi mumkin")
	for i, p := range data.Products {
		_ = f.SetCellValue(sheetSettings, cellName(1, i+2), p.Prefix)
		_ = f.SetCellValue(sheetSettings, cellName(2, i+2), p.Name)
		_ = f.SetCellValue(sheetSettings, cellName(3, i+2), yesNo(p.AllowOverpl))
	}
	boldHeader(f, sheetSettings, 3)
	_ = f.SetColWidth(sheetSettings, "A", "C", 24)
	_ = f.DeleteSheet("Sheet1")
	if idx, err := f.GetSheetIndex(sheetPlan); err == nil {
		f.SetActiveSheet(idx)
	}
	sendXLSX(c, f, "reja_"+c.Query("month")+".xlsx")
}

type planImportErr struct {
	Row   int    `json:"row"`
	Col   string `json:"col,omitempty"`
	Error string `json:"error"`
}

type planImportResult struct {
	Errors  []planImportErr `json:"errors"`
	Created int             `json:"created"`
	Updated int             `json:"updated"`
	Deleted int             `json:"deleted"`
	Applied bool            `json:"applied"`
}

func parseExcelDate(s string) (time.Time, bool) {
	for _, l := range []string{"2006-01-02", "02.01.2006", "01-02-06", "1/2/06", "1/2/2006", "2006/01/02"} {
		if t, err := time.Parse(l, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// planImport oylik rejani Excel dan yuklaydi. apply=1 bo'lmasa faqat tekshiradi.
// Bo'sh katak = 0 (qator o'chiriladi). Tasdiqlangan/o'tgan kunlar o'zgartirilmaydi: farq bo'lsa xato.
func (s *Server) planImport(c *gin.Context) {
	lineID, ok := queryInt(c, "line_id")
	if !ok {
		return
	}
	first, last, ok := s.parseMonth(c.Query("month"))
	if !ok {
		badRequest(c, "Oy formati YYYY-MM bo'lishi kerak")
		return
	}
	f, ok := openUpload(c)
	if !ok {
		return
	}
	defer f.Close()
	ctx := c.Request.Context()
	if ex, err := s.lineExists(ctx, lineID); err != nil {
		s.internal(c, err)
		return
	} else if !ex {
		fail(c, http.StatusNotFound, "Liniya topilmadi")
		return
	}
	sheet := sheetPlan
	if idx, _ := f.GetSheetIndex(sheet); idx < 0 {
		list := f.GetSheetList()
		if len(list) == 0 {
			badRequest(c, "Faylda varaq yo'q")
			return
		}
		sheet = list[0]
	}
	grid, err := f.GetRows(sheet)
	if err != nil || len(grid) < 2 {
		badRequest(c, "Reja varag'i bo'sh yoki noto'g'ri")
		return
	}

	days, err := s.monthDays(ctx, lineID, first, last)
	if err != nil {
		s.internal(c, err)
		return
	}
	dayByDate := map[string]dayDTO{}
	for _, d := range days {
		dayByDate[d.Date] = d
	}

	// mavjud qatorlar va modellar
	cur0, err := s.loadPlanMonth(ctx, lineID, first, last)
	if err != nil {
		s.internal(c, err)
		return
	}
	type ikey struct {
		date string
		no   int
		pid  int64
	}
	existing := map[ikey]int{}
	for _, it := range cur0.Items {
		existing[ikey{it.Date, it.ShiftNo, it.ProductID}] = it.PlannedQty
	}
	prodByPrefix := map[string]int64{}
	prows, err := s.DB.Query(ctx, `SELECT id, lower(prefix) FROM products WHERE deleted_at IS NULL`)
	if err != nil {
		s.internal(c, err)
		return
	}
	for prows.Next() {
		var id int64
		var p string
		if err := prows.Scan(&id, &p); err != nil {
			prows.Close()
			s.internal(c, err)
			return
		}
		prodByPrefix[p] = id
	}
	prows.Close()

	res := planImportResult{Errors: []planImportErr{}}
	addErr := func(row int, col, msg string) {
		res.Errors = append(res.Errors, planImportErr{Row: row, Col: col, Error: msg})
	}

	// ustun sarlavhalari
	type colInfo struct {
		date  string
		no    int
		label string
		ok    bool
	}
	cols := map[int]colInfo{}
	for ci := planFirstCol - 1; ci < len(grid[0]); ci++ {
		ds := rowStr(grid[0], ci)
		ns := rowStr(grid[1], ci)
		if ds == "" && ns == "" {
			continue
		}
		t, okd := parseExcelDate(ds)
		no, errn := strconv.Atoi(ns)
		info := colInfo{label: colName(ci+1) + " (" + ds + " / " + ns + ")"}
		if !okd || errn != nil || no < 1 {
			addErr(1, colName(ci+1), "Ustun sarlavhasi noto'g'ri (sana va smena raqami kerak)")
		} else if d, in := dayByDate[t.Format(dateLayout)]; !in {
			addErr(1, colName(ci+1), "Sana tanlangan oyga tegishli emas")
		} else {
			info.date, info.no, info.ok = d.Date, no, true
		}
		cols[ci] = info
	}

	// "Sozlamalar" varag'i
	allow := map[int64]bool{}
	if idx, _ := f.GetSheetIndex(sheetSettings); idx >= 0 {
		srows, _ := f.GetRows(sheetSettings)
		for i := 1; i < len(srows); i++ {
			pf := strings.ToLower(rowStr(srows[i], 0))
			if pf == "" {
				continue
			}
			pid, found := prodByPrefix[pf]
			if !found {
				addErr(i+1, sheetSettings, "Prefiks topilmadi: "+rowStr(srows[i], 0))
				continue
			}
			v, valid := parseYesNo(rowStr(srows[i], 2))
			if !valid {
				addErr(i+1, sheetSettings, "'ha' yoki 'yo'q' yozing")
				continue
			}
			allow[pid] = v
		}
	}

	tx, err := s.DB.Begin(ctx)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer tx.Rollback(ctx)

	for ri := planFirstRow - 1; ri < len(grid); ri++ {
		row := grid[ri]
		pf := strings.ToLower(rowStr(row, 0))
		if pf == "" {
			empty := true
			for ci := range cols {
				if rowStr(row, ci) != "" {
					empty = false
				}
			}
			if empty {
				continue
			}
			addErr(ri+1, "A", "Prefiks bo'sh")
			continue
		}
		pid, found := prodByPrefix[pf]
		if !found {
			addErr(ri+1, "A", "Prefiks topilmadi: "+rowStr(row, 0))
			continue
		}
		var al *bool
		if v, has := allow[pid]; has {
			al = &v
		}
		for ci, info := range cols {
			if !info.ok {
				continue
			}
			raw := rowStr(row, ci)
			qty := 0
			if raw != "" {
				n, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
				if err != nil || n < 0 || n != float64(int(n)) || n > 10_000_000 {
					addErr(ri+1, colName(ci+1), "Miqdor butun va manfiy bo'lmagan son bo'lishi kerak: "+raw)
					continue
				}
				qty = int(n)
			}
			day := dayByDate[info.date]
			shiftOK := false
			for _, sd := range day.Shifts {
				if sd.No == info.no {
					shiftOK = true
				}
			}
			if !shiftOK {
				if qty > 0 {
					addErr(ri+1, colName(ci+1), "Bu sanada "+strconv.Itoa(info.no)+"-smena yo'q")
				}
				continue
			}
			if !day.Editable {
				if existing[ikey{info.date, info.no, pid}] != qty {
					addErr(ri+1, colName(ci+1), "Kun tasdiqlangan yoki o'tib ketgan: "+info.date)
				}
				continue
			}
			action, err := applyCell(ctx, tx, lineID, info.date, info.no, pid, qty, al)
			if err != nil {
				s.internal(c, err)
				return
			}
			switch action {
			case "created":
				res.Created++
			case "updated":
				res.Updated++
			case "deleted":
				res.Deleted++
			}
		}
	}
	// faqat qatori bo'lmagan modellar uchun ham belgi o'zgarishi: mavjud qatorlarga qo'llanadi
	for pid, v := range allow {
		if _, err := tx.Exec(ctx, `
			UPDATE plan_items pi SET allow_overplan = $3, version = version + 1, updated_at = now()
			WHERE pi.line_id = $1 AND pi.product_id = $2 AND pi.plan_date BETWEEN $4::date AND $5::date
			  AND pi.plan_date >= $6::date AND pi.allow_overplan <> $3
			  AND NOT EXISTS (SELECT 1 FROM plan_days d WHERE d.line_id = pi.line_id AND d.plan_date = pi.plan_date AND d.status = 'locked')`,
			lineID, pid, v, first.Format(dateLayout), last.Format(dateLayout), s.firstOpenDate(ctx).Format(dateLayout)); err != nil {
			s.internal(c, err)
			return
		}
	}

	if c.Query("apply") == "1" && len(res.Errors) == 0 {
		s.audit(ctx, tx, cur(c).ID, "plan.import", "plan_item", itoa(lineID), nil,
			gin.H{"month": c.Query("month"), "created": res.Created, "updated": res.Updated, "deleted": res.Deleted})
		if err := tx.Commit(ctx); err != nil {
			s.internal(c, err)
			return
		}
		res.Applied = true
	}
	c.JSON(http.StatusOK, res)
}
