package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"mes/internal/shift"
)

type shiftWin struct {
	No       int       `json:"shift_no"`
	Name     string    `json:"name"`
	PlanDate string    `json:"plan_date"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Current  bool      `json:"current"`
}

// resolveShift berilgan sana va smena (bo'sh bo'lsa joriy smena) oynasini aniqlaydi.
func (s *Server) resolveShift(ctx context.Context, date string, no int) (*shiftWin, error) {
	schedules, err := s.loadSchedules(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(s.Loc)
	curNo, curDate, cs, ce, ok := shift.Current(now, schedules, s.Loc)
	if date == "" {
		if !ok {
			return nil, fmt.Errorf("hozir smena vaqti emas")
		}
		return s.winFor(schedules, curDate, curNo, cs, ce, true), nil
	}
	d, perr := time.ParseInLocation(dateLayout, date, s.Loc)
	if perr != nil {
		return nil, fmt.Errorf("sana noto'g'ri")
	}
	set, found := shift.ScheduleFor(d, schedules, s.Loc)
	if !found {
		return nil, fmt.Errorf("bu sanada smena jadvali yo'q")
	}
	for _, sd := range set.Shifts {
		if sd.No == no {
			st, en := sd.Window(d, s.Loc)
			return s.winFor(schedules, d, no, st, en, ok && curNo == no && curDate.Equal(d)), nil
		}
	}
	return nil, fmt.Errorf("bunday smena yo'q")
}

func (s *Server) winFor(schedules []shift.Schedule, d time.Time, no int, st, en time.Time, current bool) *shiftWin {
	name := strconv.Itoa(no) + "-smena"
	if set, ok := shift.ScheduleFor(d, schedules, s.Loc); ok {
		for _, sd := range set.Shifts {
			if sd.No == no && sd.Name != "" {
				name = sd.Name
			}
		}
	}
	return &shiftWin{No: no, Name: name, PlanDate: d.Format(dateLayout), Start: st, End: en, Current: current}
}

type DashLine struct {
	ID         int64      `json:"id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	State      string     `json:"state"` // no_operator | waiting | running | stopped | handover | shift_end | past
	Since      *time.Time `json:"state_since"`
	Operator   string     `json:"operator"`
	Product    string     `json:"product"`
	Reason     string     `json:"reason"`
	ReasonKind string     `json:"reason_kind"`
	Fault      string     `json:"fault"`
	Planned    int        `json:"planned"`
	Fact       int        `json:"fact"`
	LastHour   int        `json:"last_hour"`
	DownSecs   int64      `json:"downtime_seconds"`
}

type DashTotals struct {
	Fact      int   `json:"fact"`
	Planned   int   `json:"planned"`
	Running   int   `json:"running"`
	Stopped   int   `json:"stopped"`
	Handover  int   `json:"handover"`
	Idle      int   `json:"idle"`
	DownSecs  int64 `json:"downtime_seconds"`
	LineCount int   `json:"lines"`
}

type DashSnapshot struct {
	Type       string     `json:"type"`
	ServerTime time.Time  `json:"server_time"`
	Org        string     `json:"org"`
	Shift      *shiftWin  `json:"shift"`
	Totals     DashTotals `json:"totals"`
	Lines      []DashLine `json:"lines"`
}

// dashboardData tanlangan smena uchun panel ma'lumotini yig'adi (joriy smena bo'lsa, jonli holat bilan).
func (s *Server) dashboardData(ctx context.Context, win *shiftWin) (*DashSnapshot, error) {
	now := time.Now().In(s.Loc)
	eff := win.End
	if now.Before(eff) {
		eff = now
	}
	snap := &DashSnapshot{Type: "snapshot", ServerTime: now, Org: s.Cfg.OrgName, Shift: win, Lines: []DashLine{}}

	rows, err := s.DB.Query(ctx, `SELECT id, code, name FROM lines WHERE is_active AND NOT is_archived ORDER BY sort_order, lower(code)`)
	if err != nil {
		return nil, err
	}
	idx := map[int64]int{}
	for rows.Next() {
		var l DashLine
		if err := rows.Scan(&l.ID, &l.Code, &l.Name); err != nil {
			rows.Close()
			return nil, err
		}
		l.State = "past"
		if win.Current {
			l.State = "no_operator"
		}
		idx[l.ID] = len(snap.Lines)
		snap.Lines = append(snap.Lines, l)
	}
	rows.Close()

	if win.Current {
		srows, err := s.DB.Query(ctx, `
			SELECT ls.line_id, ls.state, ls.changed_at,
			       COALESCE(NULLIF(trim(u.first_name || ' ' || u.last_name), ''), u.login, ''),
			       COALESCE(p.prefix || ' ' || p.name, ''), COALESCE(r.name, ''), COALESCE(r.kind, ''),
			       COALESCE((SELECT f.name FROM downtimes d JOIN fault_types f ON f.id = d.fault_id WHERE d.line_id = ls.line_id AND d.ended_at IS NULL LIMIT 1), '')
			FROM line_status ls
			LEFT JOIN users u ON u.id = ls.operator_id
			LEFT JOIN runs ru ON ru.id = ls.run_id
			LEFT JOIN plan_items pi ON pi.id = ru.plan_item_id
			LEFT JOIN products p ON p.id = pi.product_id
			LEFT JOIN line_state_events ev ON ev.line_id = ls.line_id AND ev.ended_at IS NULL
			LEFT JOIN downtime_reasons r ON r.id = ev.reason_id`)
		if err != nil {
			return nil, err
		}
		for srows.Next() {
			var id int64
			var st, op, prod, reason, kind, fault string
			var since time.Time
			if err := srows.Scan(&id, &st, &since, &op, &prod, &reason, &kind, &fault); err != nil {
				srows.Close()
				return nil, err
			}
			if i, ok := idx[id]; ok {
				l := &snap.Lines[i]
				l.State, l.Since, l.Operator, l.Product, l.Reason, l.ReasonKind, l.Fault = st, &since, op, prod, reason, kind, fault
			}
		}
		srows.Close()
	}

	// reja, fakt, oxirgi soat
	type kv struct {
		id int64
		n  int64
	}
	scanKV := func(q string, args ...any) ([]kv, error) {
		r, err := s.DB.Query(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		var out []kv
		for r.Next() {
			var x kv
			if err := r.Scan(&x.id, &x.n); err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, r.Err()
	}
	planned, err := scanKV(`SELECT line_id, sum(planned_qty)::bigint FROM plan_items WHERE plan_date = $1::date AND shift_no = $2 GROUP BY line_id`, win.PlanDate, win.No)
	if err != nil {
		return nil, err
	}
	facts, err := scanKV(`SELECT line_id, count(*) FROM labels WHERE status = 'printed' AND printed_at >= $1 AND printed_at < $2 GROUP BY line_id`, win.Start, win.End)
	if err != nil {
		return nil, err
	}
	hour, err := scanKV(`SELECT line_id, count(*) FROM labels WHERE status = 'printed' AND printed_at >= $1 GROUP BY line_id`, now.Add(-time.Hour))
	if err != nil {
		return nil, err
	}
	down, err := scanKV(`
		SELECT line_id, COALESCE(sum(GREATEST(0, EXTRACT(EPOCH FROM (LEAST(COALESCE(ended_at, $2), $2) - GREATEST(started_at, $1)))))::bigint, 0)
		FROM line_state_events WHERE state IN ('stopped', 'handover', 'shift_end') AND started_at < $2 AND COALESCE(ended_at, $2) > $1 GROUP BY line_id`, win.Start, eff)
	if err != nil {
		return nil, err
	}
	for _, x := range planned {
		if i, ok := idx[x.id]; ok {
			snap.Lines[i].Planned = int(x.n)
		}
	}
	for _, x := range facts {
		if i, ok := idx[x.id]; ok {
			snap.Lines[i].Fact = int(x.n)
		}
	}
	for _, x := range hour {
		if i, ok := idx[x.id]; ok {
			snap.Lines[i].LastHour = int(x.n)
		}
	}
	for _, x := range down {
		if i, ok := idx[x.id]; ok {
			snap.Lines[i].DownSecs = x.n
		}
	}

	t := &snap.Totals
	t.LineCount = len(snap.Lines)
	for _, l := range snap.Lines {
		t.Fact += l.Fact
		t.Planned += l.Planned
		t.DownSecs += l.DownSecs
		switch l.State {
		case "running":
			t.Running++
		case "stopped":
			t.Stopped++
		case "handover", "shift_end":
			t.Handover++
		case "waiting", "no_operator":
			t.Idle++
		}
	}
	return snap, nil
}

// liveBuild WebSocket uchun joriy smena panelini JSON qilib beradi.
func (s *Server) liveBuild(ctx context.Context) ([]byte, error) {
	win, err := s.resolveShift(ctx, "", 0)
	if err != nil {
		return json.Marshal(gin.H{"type": "snapshot", "server_time": time.Now(), "org": s.Cfg.OrgName, "shift": nil, "totals": DashTotals{}, "lines": []DashLine{}})
	}
	snap, err := s.dashboardData(ctx, win)
	if err != nil {
		return nil, err
	}
	return json.Marshal(snap)
}

// dashboardGet HTTP orqali (qayta ulanish va o'tgan smenalar uchun): ?date=YYYY-MM-DD&shift=N
func (s *Server) dashboardGet(c *gin.Context) {
	win, ok := s.winFromQuery(c)
	if !ok {
		return
	}
	snap, err := s.dashboardData(c.Request.Context(), win)
	if err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, snap)
}

func (s *Server) winFromQuery(c *gin.Context) (*shiftWin, bool) {
	no := 0
	if v := c.Query("shift"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			badRequest(c, "Smena raqami noto'g'ri")
			return nil, false
		}
		no = n
	}
	date := c.Query("date")
	if (date == "") != (no == 0) {
		badRequest(c, "Sana va smenani birga ko'rsating")
		return nil, false
	}
	win, err := s.resolveShift(c.Request.Context(), date, no)
	if err != nil {
		fail(c, http.StatusNotFound, err.Error())
		return nil, false
	}
	return win, true
}

type timelineSeg struct {
	State      string    `json:"state"`
	Reason     string    `json:"reason"`
	Kind       string    `json:"kind"`
	Fault      string    `json:"fault,omitempty"`
	Resolution string    `json:"resolution,omitempty"`
	Note       string    `json:"note,omitempty"`
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	Secs       int64     `json:"seconds"`
}

// dashboardLine liniya tafsiloti: vaqt chizig'i, to'xtalishlar, modellar bo'yicha son, oxirgi labellar.
func (s *Server) dashboardLine(c *gin.Context) {
	lineID, ok := pathID(c, "id")
	if !ok {
		return
	}
	win, ok := s.winFromQuery(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	now := time.Now().In(s.Loc)
	eff := win.End
	if now.Before(eff) {
		eff = now
	}
	var code, name string
	if err := s.DB.QueryRow(ctx, `SELECT code, name FROM lines WHERE id = $1`, lineID).Scan(&code, &name); err != nil {
		fail(c, http.StatusNotFound, "Liniya topilmadi")
		return
	}

	erows, err := s.DB.Query(ctx, `
		SELECT e.state, COALESCE(r.name, ''), COALESCE(r.kind, ''), GREATEST(e.started_at, $2), LEAST(COALESCE(e.ended_at, $3), $3),
		       COALESCE(f.name, ''), COALESCE(d.resolution, ''), COALESCE(d.note, '')
		FROM line_state_events e LEFT JOIN downtime_reasons r ON r.id = e.reason_id
		LEFT JOIN downtimes d ON d.line_id = e.line_id AND d.started_at = e.started_at LEFT JOIN fault_types f ON f.id = d.fault_id
		WHERE e.line_id = $1 AND e.started_at < $3 AND COALESCE(e.ended_at, $3) > $2 ORDER BY e.started_at, e.id`, lineID, win.Start, eff)
	if err != nil {
		s.internal(c, err)
		return
	}
	timeline := []timelineSeg{}
	summary := map[string]int64{}
	downtimes := []timelineSeg{}
	for erows.Next() {
		var sg timelineSeg
		if err := erows.Scan(&sg.State, &sg.Reason, &sg.Kind, &sg.Start, &sg.End, &sg.Fault, &sg.Resolution, &sg.Note); err != nil {
			erows.Close()
			s.internal(c, err)
			return
		}
		sg.Secs = int64(sg.End.Sub(sg.Start).Seconds())
		timeline = append(timeline, sg)
		summary[sg.State] += sg.Secs
		if sg.State == "stopped" || sg.State == "handover" || sg.State == "shift_end" {
			downtimes = append(downtimes, sg)
		}
	}
	erows.Close()

	type prodCount struct {
		Product string `json:"product"`
		Planned int    `json:"planned"`
		Count   int    `json:"count"`
	}
	prows, err := s.DB.Query(ctx, `
		SELECT p.prefix || ' ' || p.name, pi.planned_qty,
		       (SELECT count(*) FROM labels l JOIN runs r ON r.id = l.run_id WHERE r.plan_item_id = pi.id AND l.status = 'printed' AND l.printed_at >= $3 AND l.printed_at < $4)
		FROM plan_items pi JOIN products p ON p.id = pi.product_id
		WHERE pi.line_id = $1 AND pi.plan_date = $2::date AND pi.shift_no = $5 ORDER BY lower(p.prefix)`, lineID, win.PlanDate, win.Start, win.End, win.No)
	if err != nil {
		s.internal(c, err)
		return
	}
	products := []prodCount{}
	for prows.Next() {
		var pc prodCount
		if err := prows.Scan(&pc.Product, &pc.Planned, &pc.Count); err != nil {
			prows.Close()
			s.internal(c, err)
			return
		}
		products = append(products, pc)
	}
	prows.Close()

	type lab struct {
		Serial    string    `json:"serial"`
		Product   string    `json:"product"`
		PrintedAt time.Time `json:"printed_at"`
		Operator  string    `json:"operator"`
	}
	lrows, err := s.DB.Query(ctx, `
		SELECT l.serial, l.name_snapshot, l.printed_at, COALESCE(NULLIF(trim(u.first_name || ' ' || u.last_name), ''), u.login)
		FROM labels l JOIN users u ON u.id = l.operator_id
		WHERE l.line_id = $1 AND l.status = 'printed' AND l.printed_at >= $2 AND l.printed_at < $3 ORDER BY l.printed_at DESC, l.id DESC LIMIT 20`, lineID, win.Start, win.End)
	if err != nil {
		s.internal(c, err)
		return
	}
	labels := []lab{}
	for lrows.Next() {
		var l lab
		if err := lrows.Scan(&l.Serial, &l.Product, &l.PrintedAt, &l.Operator); err != nil {
			lrows.Close()
			s.internal(c, err)
			return
		}
		labels = append(labels, l)
	}
	lrows.Close()

	c.JSON(http.StatusOK, gin.H{
		"line": gin.H{"id": lineID, "code": code, "name": name}, "shift": win, "effective_end": eff,
		"timeline": timeline, "summary": summary, "downtimes": downtimes, "products": products, "labels": labels,
	})
}

// liveWS WebSocket ulanishi: ?token=<JWT> (brauzer WebSocket sarlavha yubora olmaydi).
func (s *Server) liveWS(c *gin.Context) {
	s.Hub.Serve(c.Writer, c.Request)
}

func tokenFromQuery() gin.HandlerFunc {
	return func(c *gin.Context) {
		if t := c.Query("token"); t != "" && c.GetHeader("Authorization") == "" {
			c.Request.Header.Set("Authorization", "Bearer "+t)
		}
		c.Next()
	}
}
