package telegram

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mes/internal/reports"
	"mes/internal/shift"
)

const lookback = 48 * time.Hour

type chatRef struct {
	id    int64
	since time.Time // obuna boshlangan vaqt: shundan oldingi hodisalar yuborilmaydi
}

func (s *Service) fmtT(t time.Time) string { return t.In(s.Loc).Format("02.01.2006 15:04") }

func (s *Service) scanLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	var lastAlerts time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.poke:
		}
		now := time.Now().In(s.Loc)
		s.Scan(ctx, now)
		if now.Sub(lastAlerts) >= alertCheckEvery {
			lastAlerts = now
			s.CheckAlerts(ctx, now)
		}
	}
}

// subscribers hisobot turi bo'yicha faol chatlar.
func (s *Service) subscribers(ctx context.Context) (map[string][]chatRef, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT c.id, t.report_type, COALESCE(c.activated_at, c.created_at)
		FROM telegram_chats c JOIN telegram_chat_types t ON t.chat_id = c.id WHERE c.status = 'active'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]chatRef{}
	for rows.Next() {
		var c chatRef
		var typ string
		if err := rows.Scan(&c.id, &typ, &c.since); err != nil {
			return nil, err
		}
		out[typ] = append(out[typ], c)
	}
	return out, rows.Err()
}

// emit hodisani (agar ko'rilmagan bo'lsa) obuna bo'lgan chatlar navbatiga qo'yadi.
// Matn faqat kimdir olishi kerak bo'lganda tuziladi.
func (s *Service) emit(ctx context.Context, subs map[string][]chatRef, typ, key string, at time.Time, body func() (string, error)) {
	s.mu.Lock()
	_, done := s.seen[key]
	s.mu.Unlock()
	if done {
		return
	}
	var targets []chatRef
	for _, c := range subs[typ] {
		if !at.Before(c.since) {
			targets = append(targets, c)
		}
	}
	if len(targets) > 0 {
		text, err := body()
		if err != nil {
			s.Log.Error().Err(err).Str("hodisa", key).Msg("telegram xabari tuzilmadi")
			return
		}
		if text != "" {
			for _, c := range targets {
				if err := s.Enqueue(ctx, c.id, typ, key, text); err != nil {
					s.Log.Error().Err(err).Msg("telegram navbatiga yozib bo'lmadi")
					return
				}
			}
		}
	}
	s.mu.Lock()
	s.seen[key] = at
	s.mu.Unlock()
}

// Scan baza holatidan hisobot hodisalarini topib, navbatga qo'yadi. Takroriy chaqiruv xavfsiz (dedupe).
func (s *Service) Scan(ctx context.Context, now time.Time) {
	subs, err := s.subscribers(ctx)
	if err != nil {
		s.Log.Error().Err(err).Msg("telegram obunachilar")
		return
	}
	if len(subs) == 0 {
		return
	}
	s.mu.Lock()
	for k, t := range s.seen {
		if now.Sub(t) > lookback+24*time.Hour {
			delete(s.seen, k)
		}
	}
	s.mu.Unlock()

	if len(subs[TypeSession]) > 0 || len(subs[TypeHandover]) > 0 {
		s.scanSessions(ctx, subs, now)
	}
	if len(subs[TypeHandover]) > 0 {
		s.scanHandovers(ctx, subs, now)
	}
	if len(subs[TypeHourly]) > 0 {
		s.scanHourly(ctx, subs, now)
	}
	if len(subs[TypeShift]) > 0 || len(subs[TypePlan]) > 0 {
		s.scanShifts(ctx, subs, now)
	}
}

var endReasonText = map[string]string{
	"finish":    "ishni yakunladi",
	"handover":  "topshirdi",
	"shift_end": "smena tugadi (avtomatik)",
	"forced":    "rahbar tomonidan yopildi",
}

const opName = `COALESCE(NULLIF(trim(%[1]s.first_name || ' ' || %[1]s.last_name), ''), %[1]s.login)`

func nm(alias string) string { return fmt.Sprintf(opName, alias) }

func (s *Service) scanSessions(ctx context.Context, subs map[string][]chatRef, now time.Time) {
	q := `SELECT s.id, ln.name, ` + nm("u") + `, s.started_at, s.ended_at, COALESCE(s.end_reason, ''),
		COALESCE((SELECT ps.end_reason FROM line_sessions ps WHERE ps.line_id = s.line_id AND ps.id < s.id ORDER BY ps.id DESC LIMIT 1), ''),
		COALESCE((SELECT ` + nm("pu") + ` FROM line_sessions ps JOIN users pu ON pu.id = ps.operator_id WHERE ps.line_id = s.line_id AND ps.id < s.id ORDER BY ps.id DESC LIMIT 1), '')
		FROM line_sessions s JOIN lines ln ON ln.id = s.line_id JOIN users u ON u.id = s.operator_id
		WHERE s.started_at > $1 OR s.ended_at > $1`
	rows, err := s.DB.Query(ctx, q, now.Add(-lookback))
	if err != nil {
		s.Log.Error().Err(err).Msg("telegram: seanslarni o'qib bo'lmadi")
		return
	}
	type row struct {
		id                int64
		line, op          string
		start             time.Time
		end               *time.Time
		reason, prev, pop string
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.line, &r.op, &r.start, &r.end, &r.reason, &r.prev, &r.pop); err != nil {
			rows.Close()
			return
		}
		list = append(list, r)
	}
	rows.Close()
	for _, r := range list {
		r := r
		s.emit(ctx, subs, TypeSession, fmt.Sprintf("sess-in-%d", r.id), r.start, func() (string, error) {
			return fmt.Sprintf("🟢 Kirdi: %s\nLiniya: %s\n%s", r.op, r.line, s.fmtT(r.start)), nil
		})
		if r.end != nil {
			s.emit(ctx, subs, TypeSession, fmt.Sprintf("sess-out-%d", r.id), *r.end, func() (string, error) {
				why := endReasonText[r.reason]
				if why == "" {
					why = "chiqdi"
				}
				return fmt.Sprintf("🔴 Chiqdi: %s (%s)\nLiniya: %s\n%s", r.op, why, r.line, s.fmtT(*r.end)), nil
			})
		}
		if r.prev == "shift_end" {
			s.emit(ctx, subs, TypeHandover, fmt.Sprintf("shiftchg-%d", r.id), r.start, func() (string, error) {
				from := r.pop
				if from == "" {
					from = "—"
				}
				return fmt.Sprintf("🔄 Smena almashinuvi: %s liniyani qabul qildi\nLiniya: %s\nOldingi operator: %s\n%s", r.op, r.line, from, s.fmtT(r.start)), nil
			})
		}
	}
}

func (s *Service) scanHandovers(ctx context.Context, subs map[string][]chatRef, now time.Time) {
	q := `SELECT h.id, ln.name, ` + nm("fu") + `, COALESCE(` + nm("tu") + `, ''), h.status, h.equipment_status, h.problem_note, h.note, h.started_at, h.closed_at
		FROM handovers h JOIN lines ln ON ln.id = h.line_id
		JOIN line_sessions fs ON fs.id = h.from_session_id JOIN users fu ON fu.id = fs.operator_id
		LEFT JOIN line_sessions ts ON ts.id = h.to_session_id LEFT JOIN users tu ON tu.id = ts.operator_id
		WHERE h.started_at > $1 OR h.closed_at > $1`
	rows, err := s.DB.Query(ctx, q, now.Add(-lookback))
	if err != nil {
		s.Log.Error().Err(err).Msg("telegram: topshirishlarni o'qib bo'lmadi")
		return
	}
	type row struct {
		id                                  int64
		line, from, to, status, eq, prob, n string
		start                               time.Time
		closed                              *time.Time
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.line, &r.from, &r.to, &r.status, &r.eq, &r.prob, &r.n, &r.start, &r.closed); err != nil {
			rows.Close()
			return
		}
		list = append(list, r)
	}
	rows.Close()
	for _, r := range list {
		r := r
		s.emit(ctx, subs, TypeHandover, fmt.Sprintf("ho-start-%d", r.id), r.start, func() (string, error) {
			eq := "uskuna soz"
			if r.eq == "problem" {
				eq = "uskunada MUAMMO: " + r.prob
			}
			txt := fmt.Sprintf("🔄 Topshirish boshlandi: %s\nLiniya: %s\n%s\n%s", r.from, r.line, eq, s.fmtT(r.start))
			if r.n != "" {
				txt += "\nIzoh: " + r.n
			}
			return txt, nil
		})
		if r.closed == nil {
			continue
		}
		switch r.status {
		case "accepted":
			s.emit(ctx, subs, TypeHandover, fmt.Sprintf("ho-acc-%d", r.id), *r.closed, func() (string, error) {
				return fmt.Sprintf("✅ Qabul qilindi: %s → %s\nLiniya: %s\n%s", r.from, r.to, r.line, s.fmtT(*r.closed)), nil
			})
		case "cancelled":
			s.emit(ctx, subs, TypeHandover, fmt.Sprintf("ho-cancel-%d", r.id), *r.closed, func() (string, error) {
				return fmt.Sprintf("↩️ Topshirish bekor qilindi (%s)\nLiniya: %s\n%s", r.from, r.line, s.fmtT(*r.closed)), nil
			})
		case "forced":
			s.emit(ctx, subs, TypeHandover, fmt.Sprintf("ho-forced-%d", r.id), *r.closed, func() (string, error) {
				return fmt.Sprintf("⚠️ Topshirish majburan yopildi (%s)\nLiniya: %s\n%s", r.from, r.line, s.fmtT(*r.closed)), nil
			})
		}
	}
}

func (s *Service) scanHourly(ctx context.Context, subs map[string][]chatRef, now time.Time) {
	// mahalliy soat boshi (Truncate UTC ga nisbatan ishlaydi)
	end := time.Date(now.Year(), now.Month(), now.Day(), now.In(s.Loc).Hour(), 0, 0, 0, s.Loc)
	for k := 0; k < 6; k++ {
		he := end.Add(-time.Duration(k) * time.Hour)
		hs := he.Add(-time.Hour)
		s.emit(ctx, subs, TypeHourly, "hourly-"+he.Format("200601021504"), he, func() (string, error) {
			lrows, err := s.DB.Query(ctx, `SELECT id, name FROM lines WHERE is_active AND NOT is_archived ORDER BY sort_order, lower(code)`)
			if err != nil {
				return "", err
			}
			type ln struct {
				id   int64
				name string
			}
			var lines []ln
			for lrows.Next() {
				var l ln
				if err := lrows.Scan(&l.id, &l.name); err != nil {
					lrows.Close()
					return "", err
				}
				lines = append(lines, l)
			}
			lrows.Close()
			counts := map[int64]int64{}
			crows, err := s.DB.Query(ctx, `SELECT line_id, count(*) FROM labels WHERE status = 'printed' AND printed_at >= $1 AND printed_at < $2 GROUP BY 1`, hs, he)
			if err != nil {
				return "", err
			}
			for crows.Next() {
				var id, n int64
				if err := crows.Scan(&id, &n); err != nil {
					crows.Close()
					return "", err
				}
				counts[id] = n
			}
			crows.Close()
			if len(lines) == 0 {
				return "", nil
			}
			var b strings.Builder
			fmt.Fprintf(&b, "⏱ Soatlik chiqarish\n%s–%s (%s)\n\n", hs.Format("15:04"), he.Format("15:04"), he.Format("02.01.2006"))
			var total int64
			for _, l := range lines {
				fmt.Fprintf(&b, "%s: %d ta\n", l.name, counts[l.id])
				total += counts[l.id]
			}
			fmt.Fprintf(&b, "\nJami: %d ta", total)
			return b.String(), nil
		})
	}
}

func (s *Service) scanShifts(ctx context.Context, subs map[string][]chatRef, now time.Time) {
	schedules, err := shift.Load(ctx, s.DB, s.Loc)
	if err != nil {
		s.Log.Error().Err(err).Msg("telegram: smenalarni o'qib bo'lmadi")
		return
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.Loc)
	for d := today.AddDate(0, 0, -2); !d.After(today); d = d.AddDate(0, 0, 1) {
		set, ok := shift.ScheduleFor(d, schedules, s.Loc)
		if !ok {
			continue
		}
		for _, sd := range set.Shifts {
			st, en := sd.Window(d, s.Loc)
			if en.After(now) || now.Sub(en) > lookback {
				continue
			}
			name := sd.Name
			if name == "" {
				name = fmt.Sprintf("%d-smena", sd.No)
			}
			head := fmt.Sprintf("%s, %s %s–%s", name, d.Format("02.01.2006"), st.Format("15:04"), en.Format("15:04"))
			no, day := sd.No, d
			var rep *reports.Report
			load := func() (*reports.Report, error) {
				if rep != nil {
					return rep, nil
				}
				r, err := s.Rep.Run(ctx, "production", reports.Filter{From: day, To: day, Shift: no})
				rep = r
				return r, err
			}
			key := fmt.Sprintf("%s-%d", d.Format("20060102"), sd.No)
			s.emit(ctx, subs, TypeShift, "shift-"+key, en, func() (string, error) {
				r, err := load()
				if err != nil {
					return "", err
				}
				return shiftReportText(head, r), nil
			})
			s.emit(ctx, subs, TypePlan, "plan-"+key, en, func() (string, error) {
				r, err := load()
				if err != nil {
					return "", err
				}
				return planReportText(head, r), nil
			})
		}
	}
}

func shiftReportText(head string, r *reports.Report) string {
	if len(r.Rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "📋 Smena hisoboti\n%s\n", head)
	last := ""
	var total int64
	for _, row := range r.Rows {
		line, prod, fact := fmt.Sprint(row[0]), fmt.Sprint(row[1]), toInt(row[3])
		if line != last {
			fmt.Fprintf(&b, "\n%s:\n", line)
			last = line
		}
		fmt.Fprintf(&b, "  • %s: %d ta\n", prod, fact)
		total += fact
	}
	fmt.Fprintf(&b, "\nJami: %d ta", total)
	return b.String()
}

func planReportText(head string, r *reports.Report) string {
	if len(r.Tables) == 0 || len(r.Tables[0].Rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🎯 Reja bajarilishi\n%s\n\n", head)
	for _, row := range r.Tables[0].Rows {
		line, planned, fact := fmt.Sprint(row[0]), toInt(row[1]), toInt(row[2])
		if planned == 0 {
			fmt.Fprintf(&b, "%s: reja yo'q, chiqarilgan %d ta\n", line, fact)
			continue
		}
		pct := float64(fact) * 100 / float64(planned)
		verdict := "bajarilmadi ❌"
		if fact >= planned {
			verdict = "bajarildi ✅"
		}
		fmt.Fprintf(&b, "%s: reja %d, fakt %d (%.0f%%) — %s\n", line, planned, fact, pct, verdict)
	}
	return strings.TrimRight(b.String(), "\n")
}

func toInt(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}
