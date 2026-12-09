package opflow

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"mes/internal/shift"
)

const (
	tickInterval  = 15 * time.Second
	outageGapSecs = 60 // yurak urishi shundan uzoq to'xtagan bo'lsa, server o'chiq bo'lgan deb hisoblanadi
)

// firstBoundary after dan keyingi birinchi smena tugash vaqti (upto gacha, shu jumladan).
func (s *Service) firstBoundary(schedules []shift.Schedule, after, upto time.Time) (time.Time, bool) {
	var best time.Time
	found := false
	a := after.In(s.Loc)
	for d := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, s.Loc).AddDate(0, 0, -1); !d.After(upto); d = d.AddDate(0, 0, 1) {
		set, ok := shift.ScheduleFor(d, schedules, s.Loc)
		if !ok {
			continue
		}
		for _, sd := range set.Shifts {
			_, e := sd.Window(d, s.Loc)
			if e.After(after) && !e.After(upto) && (!found || e.Before(best)) {
				best, found = e, true
			}
		}
	}
	return best, found
}

// shiftEnd smena chegarasi (REJA.md 4.4): run va seans avtomatik yopiladi, liniya "Smena tugadi"
// (rejali to'xtalish) holatiga o'tadi va telefonda qabul qilish dialogi chiqadi. at — chegara vaqti
// (server o'chiq bo'lgan bo'lsa, retroaktiv).
func (s *Service) shiftEnd(ctx context.Context, tx pgx.Tx, st *Status, at time.Time) *OpError {
	if st.State == StateHandover {
		if h, err := lockPendingHandover(ctx, tx, st.LineID); err == nil {
			_, _ = tx.Exec(ctx, `UPDATE handovers SET status = 'cancelled', closed_at = $2 WHERE id = $1`, h.ID, at)
			_, _ = tx.Exec(ctx, `INSERT INTO handover_events (handover_id, at, kind, note) VALUES ($1, $2, 'comment', 'smena tugadi: topshirish bekor qilindi')`, h.ID, at)
		}
	}
	if err := closeDowntime(ctx, tx, st, at, false); err != nil {
		return internalErr(err)
	}
	if st.RunID != nil {
		if err := closeRun(ctx, tx, *st.RunID, "shift_end", false, at); err != nil {
			return internalErr(err)
		}
	}
	if st.SessionID != nil {
		if _, err := tx.Exec(ctx, `UPDATE line_sessions SET ended_at = GREATEST($2, started_at), end_reason = 'shift_end' WHERE id = $1 AND ended_at IS NULL`, *st.SessionID, at); err != nil {
			return internalErr(err)
		}
	}
	rid, err := s.systemReasonID(ctx, tx, "shift_end")
	if err != nil {
		return internalErr(err)
	}
	st.RunID, st.SessionID, st.OperatorID = nil, nil, nil
	if err := openDowntime(ctx, tx, st, rid, "", "system", at); err != nil {
		return internalErr(err)
	}
	return s.wrap(s.transition(ctx, tx, st, StateShiftEnd, &rid, nil, nil, nil, at))
}

// Tick bir marta: yurak urishi + smena chegarasidan o'tgan seanslarni yopish.
func (s *Service) Tick(ctx context.Context, now time.Time) error {
	if _, err := s.DB.Exec(ctx, `INSERT INTO system_heartbeat (id, at) VALUES (1, $1) ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at`, now); err != nil {
		return err
	}
	rows, err := s.DB.Query(ctx, `
		SELECT ls.line_id, sess.id, sess.started_at FROM line_status ls JOIN line_sessions sess ON sess.id = ls.session_id
		WHERE ls.session_id IS NOT NULL AND sess.ended_at IS NULL AND ($1::bigint[] IS NULL OR ls.line_id = ANY($1))`, s.lineFilter())
	if err != nil {
		return err
	}
	type cand struct {
		line, sess int64
		started    time.Time
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.line, &c.sess, &c.started); err != nil {
			rows.Close()
			return err
		}
		cands = append(cands, c)
	}
	rows.Close()
	if len(cands) == 0 {
		return nil
	}
	schedules, err := shift.Load(ctx, s.DB, s.Loc)
	if err != nil {
		return err
	}
	var firstErr error
	for _, c := range cands {
		b, ok := s.firstBoundary(schedules, c.started, now)
		if !ok {
			continue
		}
		err := s.withLine(ctx, c.line, func(tx pgx.Tx, st *Status) *OpError {
			if st.SessionID == nil || *st.SessionID != c.sess {
				return nil // seans shu orada almashgan
			}
			return s.shiftEnd(ctx, tx, st, b)
		})
		if err != nil {
			s.Log.Error().Err(err).Int64("line", c.line).Msg("smena chegarasini bajarib bo'lmadi")
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.Log.Info().Int64("line", c.line).Time("chegara", b).Msg("smena tugadi: seans yopildi")
	}
	return firstErr
}

// RunScheduler har tickInterval da Tick ni chaqiradi (ctx bekor bo'lguncha).
func (s *Service) RunScheduler(ctx context.Context) {
	t := time.NewTicker(tickInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Tick(ctx, s.now()); err != nil && ctx.Err() == nil {
				s.Log.Error().Err(err).Msg("scheduler")
			}
		}
	}
}

// Recover server ishga tushganda chaqiriladi (REJA.md 4.7): o'tkazib yuborilgan smena chegaralarini
// chegara vaqti bilan retroaktiv bajaradi va o'chiq turgan vaqtni "tizim ishlamagan" (system_down) deb belgilaydi.
func (s *Service) Recover(ctx context.Context, now time.Time) error {
	var h time.Time
	err := s.DB.QueryRow(ctx, `SELECT at FROM system_heartbeat WHERE id = 1`).Scan(&h)
	if err == pgx.ErrNoRows || now.Sub(h) < outageGapSecs*time.Second {
		return s.Tick(ctx, now)
	}
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT line_id FROM line_state_events WHERE ended_at IS NULL AND ($1::bigint[] IS NULL OR line_id = ANY($1))`, s.lineFilter())
	if err != nil {
		return err
	}
	var lines []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		lines = append(lines, id)
	}
	rows.Close()
	schedules, err := shift.Load(ctx, s.DB, s.Loc)
	if err != nil {
		return err
	}
	for _, lineID := range lines {
		err := s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
			var evStart time.Time
			if err := tx.QueryRow(ctx, `SELECT started_at FROM line_state_events WHERE line_id = $1 AND ended_at IS NULL`, lineID).Scan(&evStart); err != nil {
				return internalErr(err)
			}
			cut := h
			if evStart.After(cut) {
				cut = evStart
			}
			var boundary time.Time
			hasB := false
			if st.SessionID != nil {
				var started time.Time
				if err := tx.QueryRow(ctx, `SELECT started_at FROM line_sessions WHERE id = $1`, *st.SessionID).Scan(&started); err != nil {
					return internalErr(err)
				}
				boundary, hasB = s.firstBoundary(schedules, started, now)
			}
			switch {
			case !hasB:
				return s.markSystemDown(ctx, tx, st, cut, now, true)
			case boundary.After(cut):
				if oe := s.markSystemDown(ctx, tx, st, cut, boundary, false); oe != nil {
					return oe
				}
				return s.shiftEnd(ctx, tx, st, boundary)
			default:
				return s.shiftEnd(ctx, tx, st, boundary)
			}
		})
		if err != nil {
			s.Log.Error().Err(err).Int64("line", lineID).Msg("tiklash")
		}
	}
	s.Log.Warn().Time("dan", h).Time("gacha", now).Msg("server o'chiq turgan: tizim ishlamagan davri belgilandi")
	return s.Tick(ctx, now)
}

// markSystemDown [from, to) oralig'ini "tizim ishlamagan" deb belgilaydi; reopen bo'lsa, oldingi holat to dan davom etadi.
func (s *Service) markSystemDown(ctx context.Context, tx pgx.Tx, st *Status, from, to time.Time, reopen bool) *OpError {
	if !to.After(from) {
		return nil
	}
	var state string
	var reason, run, sess *int64
	err := tx.QueryRow(ctx, `
		UPDATE line_state_events SET ended_at = $2 WHERE line_id = $1 AND ended_at IS NULL
		RETURNING state, reason_id, run_id, session_id`, st.LineID, from).Scan(&state, &reason, &run, &sess)
	if err != nil {
		return internalErr(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO line_state_events (line_id, state, started_at, ended_at) VALUES ($1, 'system_down', $2, $3)`, st.LineID, from, to); err != nil {
		return internalErr(err)
	}
	if !reopen {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO line_state_events (line_id, state, reason_id, run_id, session_id, started_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		st.LineID, state, reason, run, sess, to); err != nil {
		return internalErr(err)
	}
	_, err = tx.Exec(ctx, `UPDATE line_status SET changed_at = $2 WHERE line_id = $1`, st.LineID, to)
	return s.wrap(err)
}

func (s *Service) lineFilter() any {
	if len(s.onlyLines) == 0 {
		return nil
	}
	return s.onlyLines
}
