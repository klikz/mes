package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"mes/internal/reports"
)

func parseIDs(raw string) ([]int64, bool) {
	var out []int64
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n <= 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// parseReportFilter umumiy filtrlarni so'rovdan o'qiydi (REJA.md 11.1).
func (s *Server) parseReportFilter(c *gin.Context) (reports.Filter, bool) {
	var f reports.Filter
	today := s.today()
	f.From, f.To = today, today
	parseDate := func(key string, dst *time.Time) bool {
		if v := c.Query(key); v != "" {
			t, err := time.ParseInLocation(dateLayout, v, s.Loc)
			if err != nil {
				badRequest(c, "Sana noto'g'ri: "+key)
				return false
			}
			*dst = t
		}
		return true
	}
	if !parseDate("from", &f.From) || !parseDate("to", &f.To) {
		return f, false
	}
	if c.Query("from") != "" && c.Query("to") == "" {
		f.To = f.From
	}
	for key, dst := range map[string]*[]int64{"lines": &f.Lines, "products": &f.Products} {
		ids, ok := parseIDs(c.Query(key))
		if !ok {
			badRequest(c, "Filtr noto'g'ri: "+key)
			return f, false
		}
		*dst = ids
	}
	for key, dst := range map[string]*int64{"operator": &f.Operator, "category": &f.Category, "reason": &f.Reason} {
		if v := c.Query(key); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				badRequest(c, "Filtr noto'g'ri: "+key)
				return f, false
			}
			*dst = n
		}
	}
	if v := c.Query("shift"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			badRequest(c, "Smena noto'g'ri")
			return f, false
		}
		f.Shift, f.DateShift = n, n
	}
	f.Date = c.Query("date")
	f.Kind = c.Query("kind")
	if f.Kind != "" && f.Kind != "planned" && f.Kind != "unplanned" {
		badRequest(c, "Tur 'planned' yoki 'unplanned' bo'lishi kerak")
		return f, false
	}
	f.Status = c.Query("status")
	switch f.Status {
	case "", "printed", "failed", "voided", "pending":
	default:
		badRequest(c, "Holat noto'g'ri")
		return f, false
	}
	f.Q = trim(c.Query("q"))
	if v := c.Query("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := c.Query("offset"); v != "" {
		f.Offset, _ = strconv.Atoi(v)
		if f.Offset < 0 {
			f.Offset = 0
		}
	}
	return f, true
}

func validReport(name string) bool {
	for _, n := range reports.Names {
		if n == name {
			return true
		}
	}
	return false
}

func (s *Server) reportGet(c *gin.Context) {
	name := c.Param("name")
	if !validReport(name) {
		fail(c, http.StatusNotFound, "Hisobot topilmadi")
		return
	}
	f, ok := s.parseReportFilter(c)
	if !ok {
		return
	}
	rep, err := s.Rep.Run(c.Request.Context(), name, f)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, rep)
}

func (s *Server) reportExport(c *gin.Context) {
	name := c.Param("name")
	if !validReport(name) {
		fail(c, http.StatusNotFound, "Hisobot topilmadi")
		return
	}
	f, ok := s.parseReportFilter(c)
	if !ok {
		return
	}
	if name == "labels" && f.Q == "" {
		f.Limit = 1000
	}
	rep, err := s.Rep.Run(c.Request.Context(), name, f)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	c.Header("Content-Disposition", `attachment; filename="hisobot_`+name+`_`+time.Now().In(s.Loc).Format("2006-01-02")+`.xlsx"`)
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	if err := s.Rep.WriteXLSX(rep, c.Writer); err != nil {
		s.Log.Error().Err(err).Msg("hisobotni Excelga yozib bo'lmadi")
	}
}

// reportOptions filtr tanlovlari: liniyalar, operatorlar, to'xtalish toifalari va sabablari, smenalar.
func (s *Server) reportOptions(c *gin.Context) {
	ctx := c.Request.Context()
	out := gin.H{}
	type idName struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Code string `json:"code,omitempty"`
	}
	collect := func(q string, scan func(r interface{ Scan(...any) error }) (any, error)) ([]any, error) {
		rows, err := s.DB.Query(ctx, q)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		res := []any{}
		for rows.Next() {
			v, err := scan(rows)
			if err != nil {
				return nil, err
			}
			res = append(res, v)
		}
		return res, rows.Err()
	}
	var err error
	if out["lines"], err = collect(`SELECT id, code, name FROM lines WHERE NOT is_archived ORDER BY sort_order, lower(code)`, func(r interface{ Scan(...any) error }) (any, error) {
		var x idName
		return x, r.Scan(&x.ID, &x.Code, &x.Name)
	}); err != nil {
		s.internal(c, err)
		return
	}
	if out["operators"], err = collect(`
		SELECT u.id, COALESCE(NULLIF(trim(u.first_name || ' ' || u.last_name), ''), u.login) FROM users u
		WHERE EXISTS (SELECT 1 FROM user_lines ul WHERE ul.user_id = u.id) OR EXISTS (SELECT 1 FROM line_sessions s WHERE s.operator_id = u.id)
		ORDER BY 2`, func(r interface{ Scan(...any) error }) (any, error) {
		var x idName
		return x, r.Scan(&x.ID, &x.Name)
	}); err != nil {
		s.internal(c, err)
		return
	}
	if out["categories"], err = collect(`SELECT id, name FROM downtime_categories ORDER BY sort_order, name`, func(r interface{ Scan(...any) error }) (any, error) {
		var x idName
		return x, r.Scan(&x.ID, &x.Name)
	}); err != nil {
		s.internal(c, err)
		return
	}
	type reasonOpt struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		CategoryID int64  `json:"category_id"`
		Kind       string `json:"kind"`
	}
	if out["reasons"], err = collect(`SELECT id, name, category_id, kind FROM downtime_reasons ORDER BY name`, func(r interface{ Scan(...any) error }) (any, error) {
		var x reasonOpt
		return x, r.Scan(&x.ID, &x.Name, &x.CategoryID, &x.Kind)
	}); err != nil {
		s.internal(c, err)
		return
	}
	schedules, err := s.loadSchedules(ctx, s.DB)
	if err != nil {
		s.internal(c, err)
		return
	}
	shiftsOut := []gin.H{}
	if len(schedules) > 0 {
		last := schedules[len(schedules)-1]
		for _, sd := range last.Shifts {
			shiftsOut = append(shiftsOut, gin.H{"no": sd.No, "name": shiftName(sd)})
		}
	}
	out["shifts"] = shiftsOut
	out["reports"] = reports.Names
	c.JSON(http.StatusOK, out)
}

// labelVoid labelni bekor qiladi (hisob kamayadi): faqat chop etilgan label, sabab majburiy, audit log bilan.
func (s *Server) labelVoid(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || trim(req.Reason) == "" {
		badRequest(c, "Bekor qilish sababini yozing")
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(),
		`UPDATE labels SET status = 'voided', void_reason = $2, voided_by = $3, voided_at = now() WHERE id = $1 AND status = 'printed'`,
		id, trim(req.Reason), cur(c).ID)
	if err != nil {
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusConflict, "Faqat chop etilgan labelni bekor qilish mumkin")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "label.void", "label", itoa(id), nil, gin.H{"reason": trim(req.Reason)})
	s.Hub.Poke()
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// labelReprint eski labelni xuddi shu seriya bilan qayta chop etadi (labels.reprint); hisob oshmaydi.
func (s *Server) labelReprint(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		BindingID int64  `json:"binding_id"`
		Reason    string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.BindingID <= 0 || trim(req.Reason) == "" {
		badRequest(c, "Printer bog'lamasi va sababni ko'rsating")
		return
	}
	if err := s.Print.Reprint(c.Request.Context(), id, cur(c).ID, req.BindingID, trim(req.Reason), "", cur(c).Display); err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "label.reprint", "label", itoa(id), nil, gin.H{"reason": trim(req.Reason)})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
