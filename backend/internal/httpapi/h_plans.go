package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/shift"
)

const dateLayout = "2006-01-02"

type dayDTO struct {
	Date     string     `json:"date"`
	Status   string     `json:"status"` // draft | locked
	Past     bool       `json:"past"`
	Editable bool       `json:"editable"`
	Shifts   []shiftDTO `json:"shifts"`
}

type planItemDTO struct {
	ID          int64  `json:"id"`
	Date        string `json:"date"`
	ShiftNo     int    `json:"shift_no"`
	ProductID   int64  `json:"product_id"`
	PlannedQty  int    `json:"planned_qty"`
	Fact        int    `json:"fact"`
	Version     int    `json:"version"`
	AllowOverpl bool   `json:"allow_overplan"`
}

type planProductDTO struct {
	ID          int64  `json:"id"`
	Prefix      string `json:"prefix"`
	Name        string `json:"name"`
	AllowOverpl bool   `json:"allow_overplan"`
}

func (s *Server) parseMonth(m string) (time.Time, time.Time, bool) {
	t, err := time.ParseInLocation("2006-01", m, s.Loc)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return t, t.AddDate(0, 1, -1), true
}

func (s *Server) parseDate(d string) (time.Time, bool) {
	t, err := time.ParseInLocation(dateLayout, d, s.Loc)
	return t, err == nil
}

// monthDays oydagi har bir kun: smenalar, holat (o'tgan kunlar avtomatik tasdiqlangan hisoblanadi).
func (s *Server) monthDays(ctx context.Context, lineID int64, first, last time.Time) ([]dayDTO, error) {
	schedules, err := s.loadSchedules(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT plan_date, status FROM plan_days WHERE line_id = $1 AND plan_date BETWEEN $2::date AND $3::date`,
		lineID, first.Format(dateLayout), last.Format(dateLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	locked := map[string]bool{}
	for rows.Next() {
		var d time.Time
		var st string
		if err := rows.Scan(&d, &st); err != nil {
			return nil, err
		}
		locked[d.Format(dateLayout)] = st == "locked"
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := time.Now().In(s.Loc)
	var out []dayDTO
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		key := d.Format(dateLayout)
		day := dayDTO{Date: key, Past: s.dayOver(schedules, d, now), Shifts: []shiftDTO{}}
		day.Status = "draft"
		if locked[key] || day.Past {
			day.Status = "locked"
		}
		day.Editable = day.Status == "draft"
		if set, ok := shift.ScheduleFor(d, schedules, s.Loc); ok {
			for _, sd := range set.Shifts {
				day.Shifts = append(day.Shifts, shiftDTO{No: sd.No, Name: shiftName(sd), Start: sd.Start, End: sd.End})
			}
		}
		out = append(out, day)
	}
	return out, nil
}

func (s *Server) lineExists(ctx context.Context, id int64) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM lines WHERE id = $1 AND NOT is_archived)`, id).Scan(&ok)
	return ok, err
}

func queryInt(c *gin.Context, key string) (int64, bool) {
	var n int64
	for _, ch := range c.Query(key) {
		if ch < '0' || ch > '9' {
			badRequest(c, "Liniyani tanlang")
			return 0, false
		}
		n = n*10 + int64(ch-'0')
	}
	if n <= 0 {
		badRequest(c, "Liniyani tanlang")
		return 0, false
	}
	return n, true
}

type planMonthData struct {
	Days     []dayDTO
	Products []planProductDTO
	Items    []planItemDTO
}

func (s *Server) loadPlanMonth(ctx context.Context, lineID int64, first, last time.Time) (*planMonthData, error) {
	days, err := s.monthDays(ctx, lineID, first, last)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `
		SELECT pi.id, pi.plan_date, pi.shift_no, pi.product_id, pi.planned_qty, pi.allow_overplan, pi.version,
		       (SELECT count(*) FROM labels l JOIN runs r ON r.id = l.run_id WHERE r.plan_item_id = pi.id AND l.status = 'printed')
		FROM plan_items pi
		WHERE pi.line_id = $1 AND pi.plan_date BETWEEN $2::date AND $3::date
		ORDER BY pi.plan_date, pi.shift_no`, lineID, first.Format(dateLayout), last.Format(dateLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	data := &planMonthData{Days: days, Products: []planProductDTO{}, Items: []planItemDTO{}}
	pids := []int64{}
	seen := map[int64]int{}
	for rows.Next() {
		var it planItemDTO
		var d time.Time
		if err := rows.Scan(&it.ID, &d, &it.ShiftNo, &it.ProductID, &it.PlannedQty, &it.AllowOverpl, &it.Version, &it.Fact); err != nil {
			return nil, err
		}
		it.Date = d.Format(dateLayout)
		data.Items = append(data.Items, it)
		if _, ok := seen[it.ProductID]; !ok {
			seen[it.ProductID] = len(pids)
			pids = append(pids, it.ProductID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(pids) == 0 {
		return data, nil
	}
	prows, err := s.DB.Query(ctx, `SELECT id, prefix, name FROM products WHERE id = ANY($1) ORDER BY lower(prefix)`, pids)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	prodIdx := map[int64]int{}
	for prows.Next() {
		var p planProductDTO
		if err := prows.Scan(&p.ID, &p.Prefix, &p.Name); err != nil {
			return nil, err
		}
		prodIdx[p.ID] = len(data.Products)
		data.Products = append(data.Products, p)
	}
	for _, it := range data.Items {
		if it.AllowOverpl {
			if i, ok := prodIdx[it.ProductID]; ok {
				data.Products[i].AllowOverpl = true
			}
		}
	}
	return data, nil
}

func (s *Server) planMonthGet(c *gin.Context) {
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
	c.JSON(http.StatusOK, gin.H{"line_id": lineID, "month": c.Query("month"), "days": data.Days, "products": data.Products, "items": data.Items})
}

// applyCell bitta reja katagini yozadi. Qaytaradi: created | updated | deleted | "" (o'zgarmadi).
func applyCell(ctx context.Context, tx pgx.Tx, lineID int64, date string, shiftNo int, productID int64, qty int, allow *bool) (string, error) {
	var id int64
	var cur int
	var curAllow bool
	err := tx.QueryRow(ctx,
		`SELECT id, planned_qty, allow_overplan FROM plan_items WHERE line_id = $1 AND plan_date = $2::date AND shift_no = $3 AND product_id = $4 FOR UPDATE`,
		lineID, date, shiftNo, productID).Scan(&id, &cur, &curAllow)
	exists := err == nil
	if err != nil && err != pgx.ErrNoRows {
		return "", err
	}
	if !exists {
		if qty == 0 {
			return "", nil
		}
		al := false
		if allow != nil {
			al = *allow
		} else if err := tx.QueryRow(ctx,
			`SELECT COALESCE(bool_or(allow_overplan), FALSE) FROM plan_items
			 WHERE line_id = $1 AND product_id = $2 AND date_trunc('month', plan_date) = date_trunc('month', $3::date)`,
			lineID, productID, date).Scan(&al); err != nil {
			return "", err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO plan_items (line_id, plan_date, shift_no, product_id, planned_qty, allow_overplan) VALUES ($1, $2::date, $3, $4, $5, $6)`,
			lineID, date, shiftNo, productID, qty, al)
		return "created", err
	}
	if qty == 0 {
		var hasRuns bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM runs WHERE plan_item_id = $1)`, id).Scan(&hasRuns); err != nil {
			return "", err
		}
		if !hasRuns {
			_, err := tx.Exec(ctx, `DELETE FROM plan_items WHERE id = $1`, id)
			return "deleted", err
		}
		if cur == 0 {
			return "", nil
		}
		_, err := tx.Exec(ctx, `UPDATE plan_items SET planned_qty = 0, version = version + 1, updated_at = now() WHERE id = $1`, id)
		return "updated", err
	}
	newAllow := curAllow
	if allow != nil {
		newAllow = *allow
	}
	if qty == cur && newAllow == curAllow {
		return "", nil
	}
	_, err = tx.Exec(ctx,
		`UPDATE plan_items SET planned_qty = $2, allow_overplan = $3, version = version + 1, updated_at = now() WHERE id = $1`, id, qty, newAllow)
	return "updated", err
}

type cellReq struct {
	LineID      int64  `json:"line_id"`
	Date        string `json:"date"`
	ShiftNo     int    `json:"shift_no"`
	ProductID   int64  `json:"product_id"`
	PlannedQty  int    `json:"planned_qty"`
	AllowOverpl *bool  `json:"allow_overplan"`
}

func (s *Server) planCellSave(c *gin.Context) {
	var req cellReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if req.PlannedQty < 0 || req.PlannedQty > 10_000_000 {
		badRequest(c, "Reja miqdori 0 dan 10 000 000 gacha bo'lishi kerak")
		return
	}
	date, ok := s.parseDate(req.Date)
	if !ok {
		badRequest(c, "Sana noto'g'ri")
		return
	}
	ctx := c.Request.Context()
	if ex, err := s.lineExists(ctx, req.LineID); err != nil {
		s.internal(c, err)
		return
	} else if !ex {
		fail(c, http.StatusNotFound, "Liniya topilmadi")
		return
	}
	days, err := s.monthDays(ctx, req.LineID, date, date)
	if err != nil {
		s.internal(c, err)
		return
	}
	day := days[0]
	if !day.Editable {
		fail(c, http.StatusConflict, "Bu kun tasdiqlangan yoki o'tib ketgan: o'zgartirib bo'lmaydi")
		return
	}
	valid := false
	for _, sd := range day.Shifts {
		if sd.No == req.ShiftNo {
			valid = true
		}
	}
	if !valid {
		badRequest(c, "Bu sanada bunday smena yo'q")
		return
	}
	var prodOK bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND deleted_at IS NULL)`, req.ProductID).Scan(&prodOK); err != nil {
		s.internal(c, err)
		return
	}
	if !prodOK {
		fail(c, http.StatusNotFound, "Model topilmadi")
		return
	}
	var action string
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		action, err = applyCell(ctx, tx, req.LineID, req.Date, req.ShiftNo, req.ProductID, req.PlannedQty, req.AllowOverpl)
		if err == nil && action != "" {
			s.audit(ctx, tx, cur(c).ID, "plan.cell", "plan_item", "", nil, req)
		}
		return err
	})
	if err != nil {
		s.internal(c, err)
		return
	}
	s.Hub.Poke()
	c.JSON(http.StatusOK, gin.H{"action": action})
}

type overplanReq struct {
	LineID      int64  `json:"line_id"`
	Month       string `json:"month"`
	ProductID   int64  `json:"product_id"`
	AllowOverpl bool   `json:"allow_overplan"`
}

// planOverplan modelning shu oydagi tasdiqlanmagan kunlaridagi "oshib ketishi mumkin" belgisini o'zgartiradi.
func (s *Server) planOverplan(c *gin.Context) {
	var req overplanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	first, last, ok := s.parseMonth(req.Month)
	if !ok {
		badRequest(c, "Oy formati YYYY-MM bo'lishi kerak")
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(), `
		UPDATE plan_items pi SET allow_overplan = $5, version = version + 1, updated_at = now()
		WHERE pi.line_id = $1 AND pi.product_id = $2 AND pi.plan_date BETWEEN $3::date AND $4::date
		  AND pi.plan_date >= $6::date AND pi.allow_overplan <> $5
		  AND NOT EXISTS (SELECT 1 FROM plan_days d WHERE d.line_id = pi.line_id AND d.plan_date = pi.plan_date AND d.status = 'locked')`,
		req.LineID, req.ProductID, first.Format(dateLayout), last.Format(dateLayout), req.AllowOverpl, s.firstOpenDate(c.Request.Context()).Format(dateLayout))
	if err != nil {
		s.internal(c, err)
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "plan.overplan", "plan_item", "", nil, req)
	s.Hub.Poke()
	c.JSON(http.StatusOK, gin.H{"changed": tag.RowsAffected()})
}

type lockReq struct {
	LineID int64  `json:"line_id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Action string `json:"action"` // lock | unlock
}

// planLock kunlar oralig'ini tasdiqlaydi yoki tasdig'ini bekor qiladi. O'tgan kunlarga tegilmaydi.
func (s *Server) planLock(c *gin.Context) {
	var req lockReq
	if err := c.ShouldBindJSON(&req); err != nil || (req.Action != "lock" && req.Action != "unlock") {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	from, ok1 := s.parseDate(req.From)
	to, ok2 := s.parseDate(req.To)
	if !ok1 || !ok2 || to.Before(from) || to.Sub(from) > 62*24*time.Hour {
		badRequest(c, "Sanalar oralig'i noto'g'ri (ko'pi bilan 63 kun)")
		return
	}
	ctx := c.Request.Context()
	if ex, err := s.lineExists(ctx, req.LineID); err != nil {
		s.internal(c, err)
		return
	} else if !ex {
		fail(c, http.StatusNotFound, "Liniya topilmadi")
		return
	}
	if open := s.firstOpenDate(ctx); from.Before(open) {
		from = open
	}
	if to.Before(from) {
		c.JSON(http.StatusOK, gin.H{"changed": 0})
		return
	}
	status := "draft"
	if req.Action == "lock" {
		status = "locked"
	}
	u := cur(c)
	tag, err := s.DB.Exec(ctx, `
		INSERT INTO plan_days (line_id, plan_date, status, locked_by, locked_at)
		SELECT $1, d::date, $4, CASE WHEN $4 = 'locked' THEN $5::bigint END, CASE WHEN $4 = 'locked' THEN now() END
		FROM generate_series($2::date, $3::date, interval '1 day') d
		ON CONFLICT (line_id, plan_date) DO UPDATE
		SET status = EXCLUDED.status, locked_by = EXCLUDED.locked_by, locked_at = EXCLUDED.locked_at
		WHERE plan_days.status <> EXCLUDED.status`,
		req.LineID, from.Format(dateLayout), to.Format(dateLayout), status, u.ID)
	if err != nil {
		s.internal(c, err)
		return
	}
	s.audit(ctx, s.DB, u.ID, "plan."+req.Action, "plan_day", itoa(req.LineID), nil, req)
	s.Hub.Poke()
	c.JSON(http.StatusOK, gin.H{"changed": tag.RowsAffected()})
}

// dayOver kunning barcha smenalari tugaganmi: tungi smena yarim tundan keyin ham davom etgani uchun
// kecha rejasi ertalabgacha "o'tmagan" hisoblanadi (REJA.md 3C: tungi smena rejasi boshlangan kun bo'yicha).
func (s *Server) dayOver(schedules []shift.Schedule, d, now time.Time) bool {
	set, ok := shift.ScheduleFor(d, schedules, s.Loc)
	if !ok {
		return d.Before(s.today())
	}
	var last time.Time
	for _, sd := range set.Shifts {
		if _, e := sd.Window(d, s.Loc); e.After(last) {
			last = e
		}
	}
	return !now.Before(last)
}

// firstOpenDate o'zgartirish mumkin bo'lgan eng birinchi sana (bugun yoki hali tugamagan kecha).
func (s *Server) firstOpenDate(ctx context.Context) time.Time {
	today := s.today()
	schedules, err := s.loadSchedules(ctx, s.DB)
	if err != nil {
		return today
	}
	yesterday := today.AddDate(0, 0, -1)
	if !s.dayOver(schedules, yesterday, time.Now().In(s.Loc)) {
		return yesterday
	}
	return today
}
