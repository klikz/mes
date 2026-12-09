package reports

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Service) each(ctx context.Context, sql string, args []any, fn func(r pgx.Rows) error) error {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

type lineInfo struct {
	ID    int64
	Code  string
	Name  string
	Order int
}

func (s *Service) lineInfos(ctx context.Context) (map[int64]lineInfo, []lineInfo, error) {
	m := map[int64]lineInfo{}
	var list []lineInfo
	err := s.each(ctx, `SELECT id, code, name, sort_order FROM lines WHERE NOT is_archived OR EXISTS (SELECT 1 FROM line_state_events e WHERE e.line_id = lines.id) ORDER BY sort_order, lower(code)`, nil, func(r pgx.Rows) error {
		var l lineInfo
		if err := r.Scan(&l.ID, &l.Code, &l.Name, &l.Order); err != nil {
			return err
		}
		m[l.ID] = l
		list = append(list, l)
		return nil
	})
	return m, list, err
}

func (s *Service) productNames(ctx context.Context) (map[int64]string, error) {
	m := map[int64]string{}
	err := s.each(ctx, `SELECT id, prefix || ' ' || regexp_replace(name, '-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$', '') FROM products`, nil, func(r pgx.Rows) error {
		var id int64
		var n string
		if err := r.Scan(&id, &n); err != nil {
			return err
		}
		m[id] = n
		return nil
	})
	return m, err
}

type lp struct{ line, prod int64 }

// planFact oynalar bo'yicha (liniya, model) kesimida reja va fakt (chop etilgan, bekor qilinmagan labellar).
func (s *Service) planFact(ctx context.Context, wins []Win, f Filter) (planned, fact map[lp]int64, err error) {
	planned, fact = map[lp]int64{}, map[lp]int64{}
	if len(wins) == 0 {
		return
	}
	b := newQB(wins)
	q := winCTE + ` SELECT pi.line_id, pi.product_id, sum(pi.planned_qty)::bigint FROM plan_items pi
		JOIN win ON win.pd = pi.plan_date AND win.sn = pi.shift_no WHERE true` +
		b.idFilter("pi.line_id", f.Lines) + b.idFilter("pi.product_id", f.Products) + ` GROUP BY 1, 2`
	if err = s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var k lp
		var n int64
		if err := r.Scan(&k.line, &k.prod, &n); err != nil {
			return err
		}
		planned[k] = n
		return nil
	}); err != nil {
		return
	}
	b = newQB(wins)
	q = winCTE + ` SELECT l.line_id, l.product_id, count(*) FROM labels l
		JOIN win ON l.printed_at >= win.ws AND l.printed_at < win.we WHERE l.status = 'printed'` +
		b.idFilter("l.line_id", f.Lines) + b.idFilter("l.product_id", f.Products)
	if f.Operator > 0 {
		q += " AND l.operator_id = " + b.add(f.Operator)
	}
	q += ` GROUP BY 1, 2`
	err = s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var k lp
		var n int64
		if err := r.Scan(&k.line, &k.prod, &n); err != nil {
			return err
		}
		fact[k] = n
		return nil
	})
	return
}

var productionCols = []Column{
	{"line", "Liniya", "text"}, {"product", "Model", "text"}, {"planned", "Reja", "int"},
	{"fact", "Chiqarilgan", "int"}, {"pct", "Bajarilish %", "pct"}, {"over", "Reja ustidan", "int"},
}

func over(fact, plan int64) int64 {
	if fact > plan {
		return fact - plan
	}
	return 0
}

// ---------- 1. Ishlab chiqarish ----------

func (s *Service) production(ctx context.Context, f Filter) (*Report, error) {
	rep := newReport("production", "Ishlab chiqarish", f, s, productionCols)
	wins, err := s.windows(ctx, f)
	if err != nil {
		return nil, err
	}
	planned, fact, err := s.planFact(ctx, wins, f)
	if err != nil {
		return nil, err
	}
	lines, order, err := s.lineInfos(ctx)
	if err != nil {
		return nil, err
	}
	prods, err := s.productNames(ctx)
	if err != nil {
		return nil, err
	}
	keys := map[lp]bool{}
	for k := range planned {
		keys[k] = true
	}
	for k := range fact {
		keys[k] = true
	}
	ks := make([]lp, 0, len(keys))
	for k := range keys {
		ks = append(ks, k)
	}
	pos := map[int64]int{}
	for i, l := range order {
		pos[l.ID] = i
	}
	sort.Slice(ks, func(i, j int) bool {
		if pos[ks[i].line] != pos[ks[j].line] {
			return pos[ks[i].line] < pos[ks[j].line]
		}
		return prods[ks[i].prod] < prods[ks[j].prod]
	})
	var tp, tf, to int64
	perLine := map[int64][3]int64{}
	for _, k := range ks {
		p, fa := planned[k], fact[k]
		rep.Rows = append(rep.Rows, []any{lines[k.line].Name, prods[k.prod], p, fa, pctOf(fa, p), over(fa, p)})
		tp, tf, to = tp+p, tf+fa, to+over(fa, p)
		a := perLine[k.line]
		perLine[k.line] = [3]int64{a[0] + p, a[1] + fa, a[2] + over(fa, p)}
	}
	rep.Totals = []any{"Jami", "", tp, tf, pctOf(tf, tp), to}
	byLine := Table{Title: "Liniyalar bo'yicha", Columns: []Column{{"line", "Liniya", "text"}, {"planned", "Reja", "int"}, {"fact", "Chiqarilgan", "int"}, {"pct", "Bajarilish %", "pct"}, {"over", "Reja ustidan", "int"}}, Rows: [][]any{}}
	for _, l := range order {
		if a, ok := perLine[l.ID]; ok {
			byLine.Rows = append(byLine.Rows, []any{l.Name, a[0], a[1], pctOf(a[1], a[0]), a[2]})
		}
	}
	byLine.Totals = []any{"Jami", tp, tf, pctOf(tf, tp), to}
	rep.Tables = []Table{byLine}
	return rep, nil
}

// ---------- 2. To'xtalishlar ----------

const evSecs = `EXTRACT(EPOCH FROM (LEAST(COALESCE(e.ended_at, $5), win.we) - GREATEST(e.started_at, win.ws)))`

const evFrom = ` FROM line_state_events e
	JOIN win ON e.started_at < win.we AND COALESCE(e.ended_at, $5) > win.ws
	JOIN lines ln ON ln.id = e.line_id
	LEFT JOIN downtime_reasons r ON r.id = e.reason_id
	LEFT JOIN downtime_categories c ON c.id = r.category_id
	LEFT JOIN line_sessions se ON se.id = e.session_id
	LEFT JOIN users op ON op.id = se.operator_id`

// stopFilter to'xtalish hodisalari va ularning filtrlari.
func stopFilter(b *qb, f Filter, states string) string {
	w := " WHERE e.state IN (" + states + ")" + b.idFilter("e.line_id", f.Lines)
	if f.Operator > 0 {
		w += " AND se.operator_id = " + b.add(f.Operator)
	}
	if f.Reason > 0 {
		w += " AND r.id = " + b.add(f.Reason)
	}
	if f.Category > 0 {
		w += " AND r.category_id = " + b.add(f.Category)
	}
	if f.Kind != "" {
		w += " AND r.kind = " + b.add(f.Kind)
	}
	return w
}

func kindLabel(k string) string {
	switch k {
	case "planned":
		return "Rejali"
	case "unplanned":
		return "Rejasiz"
	}
	return ""
}

const stopStates = `'stopped', 'handover', 'shift_end', 'system_down'`
const reasonName = `COALESCE(r.name, CASE e.state WHEN 'system_down' THEN 'Tizim ishlamagan' ELSE e.state END)`

const downtimeLimit = 5000

func (s *Service) downtimes(ctx context.Context, f Filter) (*Report, error) {
	rep := newReport("downtimes", "To'xtalishlar", f, s, []Column{
		{"line", "Liniya", "text"}, {"start", "Boshlanish", "time"}, {"end", "Tugash", "time"}, {"dur", "Davomiylik", "dur"},
		{"reason", "Sabab", "text"}, {"category", "Toifa", "text"}, {"kind", "Tur", "text"}, {"operator", "Operator", "text"}, {"note", "Izoh", "text"},
		{"fault", "Nosozlik", "text"}, {"resolution", "Bartaraf etilgan yechim", "text"},
	})
	wins, err := s.windows(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(wins) == 0 {
		return rep, nil
	}
	b := newQB(wins)
	q := winCTE + ` SELECT ln.name, GREATEST(e.started_at, win.ws), LEAST(COALESCE(e.ended_at, $5), win.we), ROUND(` + evSecs + `)::bigint, ` + reasonName + `,
		COALESCE(c.name, ''), COALESCE(r.kind, ''), COALESCE(NULLIF(trim(op.first_name || ' ' || op.last_name), ''), op.login, ''),
		COALESCE((SELECT d.note FROM downtimes d WHERE d.line_id = e.line_id AND d.started_at = e.started_at LIMIT 1), ''),
		COALESCE((SELECT f.name FROM downtimes d JOIN fault_types f ON f.id = d.fault_id WHERE d.line_id = e.line_id AND d.started_at = e.started_at LIMIT 1), ''),
		COALESCE((SELECT d.resolution FROM downtimes d WHERE d.line_id = e.line_id AND d.started_at = e.started_at LIMIT 1), '')` +
		evFrom + stopFilter(b, f, stopStates) + ` ORDER BY ln.sort_order, lower(ln.code), 2 LIMIT ` + fmt.Sprint(downtimeLimit+1)
	var total int64
	err = s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var line, reason, cat, kind, oper, note, fault, resolution string
		var st, en time.Time
		var secs int64
		if err := r.Scan(&line, &st, &en, &secs, &reason, &cat, &kind, &oper, &note, &fault, &resolution); err != nil {
			return err
		}
		rep.Rows = append(rep.Rows, []any{line, st, en, secs, reason, cat, kindLabel(kind), oper, note, fault, resolution})
		total += secs
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(rep.Rows) > downtimeLimit {
		rep.Rows = rep.Rows[:downtimeLimit]
		rep.Note = fmt.Sprintf("Faqat birinchi %d qator ko'rsatildi: davrni yoki filtrlarni toraytiring", downtimeLimit)
		total = 0
		for _, row := range rep.Rows {
			total += row[3].(int64)
		}
	}
	rep.Total = len(rep.Rows)
	rep.Totals = []any{"Jami", nil, nil, total, "", "", "", "", "", "", ""}
	return rep, nil
}

// ---------- 3. To'xtalish tahlili ----------

func (s *Service) downtimeAnalysis(ctx context.Context, f Filter) (*Report, error) {
	rep := newReport("downtime-analysis", "To'xtalish tahlili (Pareto)", f, s, []Column{
		{"reason", "Sabab", "text"}, {"category", "Toifa", "text"}, {"kind", "Tur", "text"}, {"count", "Soni", "int"},
		{"dur", "Jami vaqt", "dur"}, {"share", "Ulushi %", "pct"}, {"cum", "Jamlanma %", "pct"},
	})
	wins, err := s.windows(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(wins) == 0 {
		return rep, nil
	}
	b := newQB(wins)
	q := winCTE + ` SELECT ` + reasonName + `, COALESCE(c.name, ''), COALESCE(r.kind, ''), count(*), COALESCE(sum(` + evSecs + `), 0)::bigint` +
		evFrom + stopFilter(b, f, stopStates) + ` GROUP BY 1, 2, 3 ORDER BY 5 DESC, 1`
	type row struct {
		reason, cat, kind string
		n, secs           int64
	}
	var rows []row
	var total, totalN int64
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var x row
		if err := r.Scan(&x.reason, &x.cat, &x.kind, &x.n, &x.secs); err != nil {
			return err
		}
		rows = append(rows, x)
		total += x.secs
		totalN += x.n
		return nil
	}); err != nil {
		return nil, err
	}
	var cum int64
	for _, x := range rows {
		cum += x.secs
		rep.Rows = append(rep.Rows, []any{x.reason, x.cat, kindLabel(x.kind), x.n, x.secs, pctOf(x.secs, total), pctOf(cum, total)})
	}
	rep.Totals = []any{"Jami", "", "", totalN, total, 100.0, nil}

	// liniyalar taqqoslash
	b = newQB(wins)
	q = winCTE + ` SELECT ln.name,
		COALESCE(sum(` + evSecs + `) FILTER (WHERE r.kind = 'planned'), 0)::bigint,
		COALESCE(sum(` + evSecs + `) FILTER (WHERE r.kind = 'unplanned'), 0)::bigint,
		COALESCE(sum(` + evSecs + `) FILTER (WHERE r.kind IS NULL), 0)::bigint,
		COALESCE(sum(` + evSecs + `), 0)::bigint` +
		evFrom + stopFilter(b, f, stopStates) + ` GROUP BY ln.id, ln.name, ln.sort_order, ln.code ORDER BY ln.sort_order, lower(ln.code)`
	byLine := Table{Title: "Liniyalar taqqoslash", Columns: []Column{{"line", "Liniya", "text"}, {"planned", "Rejali", "dur"}, {"unplanned", "Rejasiz", "dur"}, {"other", "Tizim ishlamagan", "dur"}, {"total", "Jami", "dur"}}, Rows: [][]any{}}
	var sp, su, so, st int64
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var name string
		var p, u, o, t int64
		if err := r.Scan(&name, &p, &u, &o, &t); err != nil {
			return err
		}
		byLine.Rows = append(byLine.Rows, []any{name, p, u, o, t})
		sp, su, so, st = sp+p, su+u, so+o, st+t
		return nil
	}); err != nil {
		return nil, err
	}
	byLine.Totals = []any{"Jami", sp, su, so, st}
	byKind := Table{Title: "Rejali / rejasiz", Columns: []Column{{"kind", "Tur", "text"}, {"dur", "Jami vaqt", "dur"}, {"share", "Ulushi %", "pct"}}, Rows: [][]any{
		{"Rejali", sp, pctOf(sp, st)}, {"Rejasiz", su, pctOf(su, st)}, {"Tizim ishlamagan", so, pctOf(so, st)},
	}}
	rep.Tables = []Table{byLine, byKind}

	// nosozliklar bo'yicha: necha marta, qancha vaqt, eng ko'p qo'llangan yechim
	b = newQB(wins)
	q = winCTE + ` SELECT ft.name, count(*), COALESCE(sum(` + evSecs + `), 0)::bigint,
		COALESCE((SELECT trim(x.resolution) FROM downtimes x WHERE x.fault_id = ft.id AND trim(x.resolution) <> ''
		          GROUP BY lower(trim(x.resolution)), trim(x.resolution) ORDER BY count(*) DESC LIMIT 1), '')` +
		evFrom + ` JOIN downtimes dd ON dd.line_id = e.line_id AND dd.started_at = e.started_at JOIN fault_types ft ON ft.id = dd.fault_id` +
		stopFilter(b, f, stopStates) + ` GROUP BY ft.id, ft.name ORDER BY 3 DESC, 1`
	byFault := Table{Title: "Nosozliklar bo'yicha", Columns: []Column{{"fault", "Nosozlik", "text"}, {"count", "Soni", "int"}, {"dur", "Jami vaqt", "dur"}, {"solution", "Eng ko'p qo'llangan yechim", "text"}}, Rows: [][]any{}}
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var name, sol string
		var n, secs int64
		if err := r.Scan(&name, &n, &secs, &sol); err != nil {
			return err
		}
		byFault.Rows = append(byFault.Rows, []any{name, n, secs, sol})
		return nil
	}); err != nil {
		return nil, err
	}
	if len(byFault.Rows) > 0 {
		rep.Tables = append(rep.Tables, byFault)
	}
	return rep, nil
}

// ---------- 4. Smena xulosasi ----------

func (s *Service) shiftSummary(ctx context.Context, f Filter) (*Report, error) {
	if f.Date == "" || f.DateShift < 1 {
		return nil, fmt.Errorf("smena xulosasi uchun sana va smenani ko'rsating")
	}
	d, err := time.ParseInLocation("2006-01-02", f.Date, s.Loc)
	if err != nil {
		return nil, fmt.Errorf("sana noto'g'ri")
	}
	sf := f
	sf.From, sf.To, sf.Shift = d, d, f.DateShift
	title := fmt.Sprintf("Smena xulosasi — %s, %d-smena", d.Format("02.01.2006"), f.DateShift)
	rep := newReport("shift-summary", title, sf, s, []Column{
		{"line", "Liniya", "text"}, {"planned", "Reja", "int"}, {"fact", "Chiqarilgan", "int"}, {"pct", "Bajarilish %", "pct"},
		{"run", "Ishlagan", "dur"}, {"planned_stop", "Rejali to'xtalish", "dur"}, {"unplanned_stop", "Rejasiz to'xtalish", "dur"},
		{"handover", "Topshirish / smena tugadi", "dur"}, {"waiting", "Boshlanmagan", "dur"}, {"no_operator", "Operator yo'q", "dur"}, {"system_down", "Tizim ishlamagan", "dur"},
	})
	wins, err := s.windows(ctx, sf)
	if err != nil {
		return nil, err
	}
	if len(wins) != 1 {
		return nil, fmt.Errorf("bu sanada bunday smena yo'q")
	}
	win := wins[0]
	planned, fact, err := s.planFact(ctx, wins, sf)
	if err != nil {
		return nil, err
	}
	b := newQB(wins)
	q := winCTE + ` SELECT e.line_id, CASE WHEN e.state = 'stopped' THEN 'stopped_' || COALESCE(NULLIF(r.kind, ''), 'unplanned') ELSE e.state END, COALESCE(sum(` + evSecs + `), 0)::bigint` +
		evFrom + ` WHERE true` + b.idFilter("e.line_id", f.Lines) + ` GROUP BY 1, 2`
	dist := map[int64]map[string]int64{}
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var id, secs int64
		var k string
		if err := r.Scan(&id, &k, &secs); err != nil {
			return err
		}
		if dist[id] == nil {
			dist[id] = map[string]int64{}
		}
		dist[id][k] += secs
		return nil
	}); err != nil {
		return nil, err
	}
	_, order, err := s.lineInfos(ctx)
	if err != nil {
		return nil, err
	}
	end := win.End
	if n := time.Now(); n.Before(end) {
		end = n
	}
	length := int64(end.Sub(win.Start).Seconds())
	if length < 0 {
		length = 0
	}
	filterLines := map[int64]bool{}
	for _, id := range f.Lines {
		filterLines[id] = true
	}
	var tot [10]int64
	for _, l := range order {
		if len(filterLines) > 0 && !filterLines[l.ID] {
			continue
		}
		var p, fa int64
		for k, v := range planned {
			if k.line == l.ID {
				p += v
			}
		}
		for k, v := range fact {
			if k.line == l.ID {
				fa += v
			}
		}
		d := dist[l.ID]
		var sum int64
		for _, v := range d {
			sum += v
		}
		gap := length - sum
		if gap < 0 {
			gap = 0
		}
		vals := [10]int64{p, fa, 0, d["running"], d["stopped_planned"], d["stopped_unplanned"], d["handover"] + d["shift_end"], d["waiting"], d["no_operator"] + gap, d["system_down"]}
		if p == 0 && fa == 0 && sum == 0 && l.ID != 0 && length == 0 {
			continue
		}
		rep.Rows = append(rep.Rows, []any{l.Name, p, fa, pctOf(fa, p), vals[3], vals[4], vals[5], vals[6], vals[7], vals[8], vals[9]})
		for i := range vals {
			tot[i] += vals[i]
		}
	}
	rep.Totals = []any{"Jami", tot[0], tot[1], pctOf(tot[1], tot[0]), tot[3], tot[4], tot[5], tot[6], tot[7], tot[8], tot[9]}
	prod, err := s.production(ctx, sf)
	if err != nil {
		return nil, err
	}
	prod.Table.Title = "Mahsulotlar bo'yicha"
	rep.Tables = []Table{prod.Table}
	rep.Period = fmt.Sprintf("%s – %s", win.Start.Format("02.01.2006 15:04"), win.End.Format("02.01.2006 15:04"))
	return rep, nil
}

// ---------- 5. Soatlik dinamika ----------

func (s *Service) hourly(ctx context.Context, f Filter) (*Report, error) {
	if int(f.To.Sub(f.From).Hours()/24) >= 31 {
		return nil, fmt.Errorf("soatlik hisobot uchun davr 31 kundan oshmasligi kerak")
	}
	rep := newReport("hourly", "Soatlik dinamika", f, s, []Column{{"hour", "Soat", "text"}})
	wins, err := s.windows(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(wins) == 0 {
		return rep, nil
	}
	b := newQB(wins)
	tz := b.add(s.Loc.String())
	q := winCTE + ` SELECT l.line_id, to_char(date_trunc('hour', l.printed_at AT TIME ZONE ` + tz + `), 'YYYY-MM-DD HH24:MI'), count(*)
		FROM labels l JOIN win ON l.printed_at >= win.ws AND l.printed_at < win.we WHERE l.status = 'printed'` +
		b.idFilter("l.line_id", f.Lines) + b.idFilter("l.product_id", f.Products)
	if f.Operator > 0 {
		q += " AND l.operator_id = " + b.add(f.Operator)
	}
	q += ` GROUP BY 1, 2`
	data := map[string]map[int64]int64{}
	seenLines := map[int64]bool{}
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var id, n int64
		var h string
		if err := r.Scan(&id, &h, &n); err != nil {
			return err
		}
		if data[h] == nil {
			data[h] = map[int64]int64{}
		}
		data[h][id] = n
		seenLines[id] = true
		return nil
	}); err != nil {
		return nil, err
	}
	labels := make([]string, 0, len(data))
	if f.From.Equal(f.To) {
		for h := 0; h < 24; h++ {
			labels = append(labels, fmt.Sprintf("%s %02d:00", f.From.Format("2006-01-02"), h))
		}
	} else {
		for h := range data {
			labels = append(labels, h)
		}
		sort.Strings(labels)
	}
	lines, order, err := s.lineInfos(ctx)
	if err != nil {
		return nil, err
	}
	var used []lineInfo
	for _, l := range order {
		if seenLines[l.ID] {
			used = append(used, l)
		}
	}
	for _, l := range used {
		rep.Columns = append(rep.Columns, Column{fmt.Sprintf("l%d", l.ID), lines[l.ID].Name, "int"})
	}
	rep.Columns = append(rep.Columns, Column{"total", "Jami", "int"})
	colTot := make([]int64, len(used)+1)
	for _, h := range labels {
		label := h
		if f.From.Equal(f.To) {
			label = h[11:]
		}
		row := []any{label}
		var sum int64
		for i, l := range used {
			v := data[h][l.ID]
			row = append(row, v)
			sum += v
			colTot[i] += v
		}
		row = append(row, sum)
		colTot[len(used)] += sum
		rep.Rows = append(rep.Rows, row)
	}
	totals := []any{"Jami"}
	for _, v := range colTot {
		totals = append(totals, v)
	}
	rep.Totals = totals
	return rep, nil
}

// ---------- 6. Operatorlar ----------

func (s *Service) operators(ctx context.Context, f Filter) (*Report, error) {
	rep := newReport("operators", "Operatorlar", f, s, []Column{
		{"operator", "Operator", "text"}, {"fact", "Chiqarilgan", "int"}, {"work", "Ish vaqti (seans)", "dur"},
		{"sessions", "Seanslar", "int"}, {"first", "Birinchi kirish", "time"}, {"last", "Oxirgi chiqish", "time"},
	})
	wins, err := s.windows(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(wins) == 0 {
		return rep, nil
	}
	type op struct {
		name     string
		fact     int64
		work     int64
		sessions int64
		first    *time.Time
		last     *time.Time
		open     bool
	}
	ops := map[int64]*op{}
	get := func(id int64, name string) *op {
		o := ops[id]
		if o == nil {
			o = &op{name: name}
			ops[id] = o
		}
		return o
	}
	opName := `COALESCE(NULLIF(trim(u.first_name || ' ' || u.last_name), ''), u.login)`

	b := newQB(wins)
	q := winCTE + ` SELECT l.operator_id, ` + opName + `, count(*) FROM labels l JOIN win ON l.printed_at >= win.ws AND l.printed_at < win.we
		JOIN users u ON u.id = l.operator_id WHERE l.status = 'printed'` + b.idFilter("l.line_id", f.Lines) + b.idFilter("l.product_id", f.Products)
	if f.Operator > 0 {
		q += " AND l.operator_id = " + b.add(f.Operator)
	}
	q += ` GROUP BY 1, 2`
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var id, n int64
		var name string
		if err := r.Scan(&id, &name, &n); err != nil {
			return err
		}
		get(id, name).fact += n
		return nil
	}); err != nil {
		return nil, err
	}

	b = newQB(wins)
	q = winCTE + ` SELECT se.operator_id, ` + opName + `, ln.name, GREATEST(se.started_at, win.ws), LEAST(COALESCE(se.ended_at, $5), win.we),
		COALESCE(se.end_reason, ''), se.ended_at IS NULL
		FROM line_sessions se JOIN win ON se.started_at < win.we AND COALESCE(se.ended_at, $5) > win.ws
		JOIN users u ON u.id = se.operator_id JOIN lines ln ON ln.id = se.line_id WHERE true` + b.idFilter("se.line_id", f.Lines)
	if f.Operator > 0 {
		q += " AND se.operator_id = " + b.add(f.Operator)
	}
	q += ` ORDER BY 2, 4`
	sess := Table{Title: "Seanslar", Columns: []Column{{"operator", "Operator", "text"}, {"line", "Liniya", "text"}, {"start", "Kirish", "time"}, {"end", "Chiqish", "time"}, {"dur", "Davomiylik", "dur"}, {"reason", "Yakun sababi", "text"}}, Rows: [][]any{}}
	endLabel := map[string]string{"": "Davom etmoqda", "finish": "Ishni yakunladi", "handover": "Topshirdi", "shift_end": "Smena tugadi", "forced": "Majburan yopildi", "operator": "Operator"}
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var id int64
		var name, line, reason string
		var st, en time.Time
		var open bool
		if err := r.Scan(&id, &name, &line, &st, &en, &reason, &open); err != nil {
			return err
		}
		o := get(id, name)
		secs := int64(en.Sub(st).Seconds())
		if secs < 0 {
			secs = 0
		}
		o.work += secs
		o.sessions++
		if o.first == nil || st.Before(*o.first) {
			t := st
			o.first = &t
		}
		if o.last == nil || en.After(*o.last) {
			t := en
			o.last = &t
		}
		o.open = o.open || open
		lbl := endLabel[reason]
		if open {
			lbl = endLabel[""]
		}
		sess.Rows = append(sess.Rows, []any{name, line, st, en, secs, lbl})
		return nil
	}); err != nil {
		return nil, err
	}
	list := make([]*op, 0, len(ops))
	for _, o := range ops {
		list = append(list, o)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].fact != list[j].fact {
			return list[i].fact > list[j].fact
		}
		return list[i].name < list[j].name
	})
	var tf, tw, ts int64
	for _, o := range list {
		var first, last any
		if o.first != nil {
			first = *o.first
		}
		if o.last != nil && !o.open {
			last = *o.last
		}
		rep.Rows = append(rep.Rows, []any{o.name, o.fact, o.work, o.sessions, first, last})
		tf, tw, ts = tf+o.fact, tw+o.work, ts+o.sessions
	}
	rep.Totals = []any{"Jami", tf, tw, ts, nil, nil}
	rep.Tables = []Table{sess}
	return rep, nil
}

// ---------- 7. Labellar jurnali ----------

func statusLabel(s string) string {
	switch s {
	case "printed":
		return "Chop etilgan"
	case "failed":
		return "Xato"
	case "voided":
		return "Bekor qilingan"
	case "pending":
		return "Chop etilmoqda"
	}
	return s
}

func (s *Service) labels(ctx context.Context, f Filter) (*Report, error) {
	rep := newReport("labels", "Labellar jurnali", f, s, []Column{
		{"id", "ID", "id"}, {"serial", "Seriya", "text"}, {"product", "Model", "text"}, {"line", "Liniya", "text"}, {"time", "Vaqt", "time"},
		{"operator", "Operator", "text"}, {"status", "Holat", "text"}, {"note", "Sabab / xato", "text"}, {"reprints", "Qayta chop etish", "int"},
	})
	var wins []Win
	if f.Q == "" {
		var err error
		if wins, err = s.windows(ctx, f); err != nil {
			return nil, err
		}
		if len(wins) == 0 {
			return rep, nil
		}
	} else {
		rep.Period = "Seriya bo'yicha qidiruv (barcha vaqt)"
	}
	b := newQB(wins)
	join, where := "", " WHERE true"
	if f.Q != "" {
		where += " AND l.serial ILIKE " + b.add("%"+f.Q+"%")
	} else {
		join = ` JOIN win ON COALESCE(l.printed_at, l.created_at) >= win.ws AND COALESCE(l.printed_at, l.created_at) < win.we`
	}
	where += b.idFilter("l.line_id", f.Lines) + b.idFilter("l.product_id", f.Products)
	if f.Operator > 0 {
		where += " AND l.operator_id = " + b.add(f.Operator)
	}
	if f.Status != "" {
		where += " AND l.status = " + b.add(f.Status)
	}
	base := ` FROM labels l` + join + ` JOIN lines ln ON ln.id = l.line_id JOIN users u ON u.id = l.operator_id` + where
	var total int64
	if err := s.DB.QueryRow(ctx, winCTE+` SELECT count(*)`+base, b.args...).Scan(&total); err != nil {
		return nil, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	q := winCTE + ` SELECT l.id, l.serial, l.prefix_snapshot || ' ' || l.name_snapshot, ln.name, COALESCE(l.printed_at, l.created_at),
		COALESCE(NULLIF(trim(u.first_name || ' ' || u.last_name), ''), u.login), l.status,
		CASE WHEN l.status = 'voided' THEN l.void_reason WHEN l.status = 'failed' THEN l.error ELSE '' END,
		(SELECT count(*) FROM label_reprints rp WHERE rp.label_id = l.id)` + base +
		` ORDER BY COALESCE(l.printed_at, l.created_at) DESC, l.id DESC LIMIT ` + b.add(limit) + ` OFFSET ` + b.add(offset)
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var id, rp int64
		var serial, prod, line, oper, st, note string
		var t time.Time
		if err := r.Scan(&id, &serial, &prod, &line, &t, &oper, &st, &note, &rp); err != nil {
			return err
		}
		rep.Rows = append(rep.Rows, []any{id, serial, prod, line, t, oper, statusLabel(st), note, rp})
		return nil
	}); err != nil {
		return nil, err
	}
	rep.Total = int(total)
	return rep, nil
}

// ---------- 8. Topshirishlar ----------

func (s *Service) handovers(ctx context.Context, f Filter) (*Report, error) {
	rep := newReport("handovers", "Topshirishlar", f, s, []Column{
		{"kind", "Tur", "text"}, {"line", "Liniya", "text"}, {"time", "Vaqt", "time"}, {"from", "Kim (chiquvchi)", "text"},
		{"to", "Kimga (qabul qilgan)", "text"}, {"accepted", "Qabul vaqti", "time"}, {"wait", "Kutish", "dur"},
		{"status", "Holat", "text"}, {"equipment", "Uskuna", "text"}, {"note", "Izoh", "text"},
	})
	wins, err := s.windows(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(wins) == 0 {
		return rep, nil
	}
	name := func(a string) string {
		return `COALESCE(NULLIF(trim(` + a + `.first_name || ' ' || ` + a + `.last_name), ''), ` + a + `.login, '')`
	}
	type item struct {
		t   time.Time
		row []any
	}
	var items []item

	b := newQB(wins)
	q := winCTE + ` SELECT ln.name, h.started_at, ` + name("fu") + `, ` + name("tu") + `, h.closed_at, h.status, h.equipment_status, h.problem_note, h.note
		FROM handovers h JOIN win ON h.started_at >= win.ws AND h.started_at < win.we JOIN lines ln ON ln.id = h.line_id
		JOIN line_sessions fs ON fs.id = h.from_session_id JOIN users fu ON fu.id = fs.operator_id
		LEFT JOIN line_sessions ts ON ts.id = h.to_session_id LEFT JOIN users tu ON tu.id = ts.operator_id WHERE true` + b.idFilter("h.line_id", f.Lines)
	if f.Operator > 0 {
		q += " AND (fs.operator_id = " + b.add(f.Operator) + " OR ts.operator_id = $" + fmt.Sprint(len(b.args)) + ")"
	}
	statusL := map[string]string{"pending": "Kutilmoqda", "accepted": "Qabul qilindi", "cancelled": "Bekor qilindi", "forced": "Majburan yopildi"}
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var line, from, to, status, eq, prob, note string
		var st time.Time
		var closed *time.Time
		if err := r.Scan(&line, &st, &from, &to, &closed, &status, &eq, &prob, &note); err != nil {
			return err
		}
		var accepted, wait any
		if closed != nil && status == "accepted" {
			accepted = *closed
			wait = int64(closed.Sub(st).Seconds())
		}
		eqL := "Soz"
		if eq == "problem" {
			eqL = "Muammo: " + prob
		}
		items = append(items, item{st, []any{"Topshirish", line, st, from, to, accepted, wait, statusL[status], eqL, note}})
		return nil
	}); err != nil {
		return nil, err
	}

	b = newQB(wins)
	q = winCTE + ` SELECT ln.name, se.ended_at, ` + name("fu") + `, ` + name("nu") + `, ns.started_at
		FROM line_sessions se JOIN win ON se.ended_at >= win.ws AND se.ended_at < win.we JOIN lines ln ON ln.id = se.line_id
		JOIN users fu ON fu.id = se.operator_id
		LEFT JOIN LATERAL (SELECT s2.operator_id, s2.started_at FROM line_sessions s2 WHERE s2.line_id = se.line_id AND s2.started_at >= se.ended_at ORDER BY s2.started_at LIMIT 1) ns ON true
		LEFT JOIN users nu ON nu.id = ns.operator_id
		WHERE se.end_reason = 'shift_end'` + b.idFilter("se.line_id", f.Lines)
	if f.Operator > 0 {
		q += " AND (se.operator_id = " + b.add(f.Operator) + " OR ns.operator_id = $" + fmt.Sprint(len(b.args)) + ")"
	}
	if err := s.each(ctx, q, b.args, func(r pgx.Rows) error {
		var line, from, to string
		var ended time.Time
		var acc *time.Time
		if err := r.Scan(&line, &ended, &from, &to, &acc); err != nil {
			return err
		}
		var accepted, wait any
		status := "Qabul kutilmoqda"
		if acc != nil {
			accepted = *acc
			wait = int64(acc.Sub(ended).Seconds())
			status = "Qabul qilindi"
		}
		items = append(items, item{ended, []any{"Smena tugashi", line, ended, from, to, accepted, wait, status, "", ""}})
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool { return items[i].t.After(items[j].t) })
	for _, it := range items {
		rep.Rows = append(rep.Rows, it.row)
	}
	rep.Total = len(items)
	return rep, nil
}
