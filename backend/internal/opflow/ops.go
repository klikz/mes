package opflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func displayName(first, last, login string) string {
	n := strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
	if n == "" {
		return login
	}
	return n
}

func (s *Service) operatorName(ctx context.Context, q queryer, id int64) string {
	var login, first, last string
	if err := q.QueryRow(ctx, `SELECT login, first_name, last_name FROM users WHERE id = $1`, id).Scan(&login, &first, &last); err != nil {
		return ""
	}
	return displayName(first, last, login)
}

// ---- umumiy tranzaksiya ichidagi yordamchilar ----

// closeRun runni yopadi. result: reja miqdoriga yetgan bo'lsa done, aks holda not_completed
// (forceNotCompleted bo'lsa har doim not_completed).
func closeRun(ctx context.Context, tx pgx.Tx, runID int64, endReason string, forceNotCompleted bool, at time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE runs r SET status = 'finished', ended_at = GREATEST($2, r.started_at), end_reason = $3,
		       result = CASE WHEN NOT $4 AND (SELECT count(*) FROM labels l JOIN runs r2 ON r2.id = l.run_id
		                                       WHERE r2.plan_item_id = r.plan_item_id AND l.status = 'printed')
		                                      >= (SELECT planned_qty FROM plan_items WHERE id = r.plan_item_id)
		                THEN 'done' ELSE 'not_completed' END
		WHERE r.id = $1 AND r.status = 'running'`, runID, at, endReason, forceNotCompleted)
	return err
}

func openDowntime(ctx context.Context, tx pgx.Tx, st *Status, reasonID int64, note, source string, at time.Time) error {
	return openDowntimeFault(ctx, tx, st, reasonID, nil, note, source, at)
}

func openDowntimeFault(ctx context.Context, tx pgx.Tx, st *Status, reasonID int64, faultID *int64, note, source string, at time.Time) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO downtimes (line_id, run_id, session_id, reason_id, fault_id, started_at, note, source) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		st.LineID, st.RunID, st.SessionID, reasonID, faultID, at, note, source)
	return err
}

// closeDowntime ochiq to'xtalishni yopadi. Operator ochgan to'xtalish eng qisqa chegaradan (min_downtime_seconds)
// qisqa bo'lsa, `ignored` deb belgilanadi: uning holat davri o'chirilib, oldingi davr davom ettiriladi
// (vaqt ish vaqtiga qo'shiladi, 9.2). ignore=false bo'lsa chegara qo'llanmaydi.
func closeDowntime(ctx context.Context, tx pgx.Tx, st *Status, at time.Time, applyMin bool) error {
	var id int64
	var started time.Time
	var source string
	var minSec int
	err := tx.QueryRow(ctx, `
		SELECT d.id, d.started_at, d.source, l.min_downtime_seconds FROM downtimes d JOIN lines l ON l.id = d.line_id
		WHERE d.line_id = $1 AND d.ended_at IS NULL FOR UPDATE OF d`, st.LineID).Scan(&id, &started, &source, &minSec)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if at.Before(started) {
		at = started
	}
	ignored := applyMin && source == "operator" && minSec > 0 && at.Sub(started) < time.Duration(minSec)*time.Second
	if _, err := tx.Exec(ctx, `UPDATE downtimes SET ended_at = $2, ignored = $3 WHERE id = $1`, id, at, ignored); err != nil {
		return err
	}
	if !ignored || st.State != StateStopped {
		return nil
	}
	// qisqa to'xtalish: holat davrini o'chirib, oldingi davrni qayta ochamiz
	var evID int64
	var evStart time.Time
	if err := tx.QueryRow(ctx, `SELECT id, started_at FROM line_state_events WHERE line_id = $1 AND ended_at IS NULL AND state = 'stopped'`, st.LineID).Scan(&evID, &evStart); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	var prevID int64
	err = tx.QueryRow(ctx, `SELECT id FROM line_state_events WHERE line_id = $1 AND ended_at = $2 AND state IN ('running', 'waiting') ORDER BY id DESC LIMIT 1`, st.LineID, evStart).Scan(&prevID)
	if err == pgx.ErrNoRows {
		return nil // oldingi davr topilmadi: to'xtalish davri oddiy yopiladi
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM line_state_events WHERE id = $1`, evID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE line_state_events SET ended_at = NULL WHERE id = $1`, prevID)
	return err
}

// stopReason operator tanlay oladigan sababni tekshiradi (tizim sabablari operatorga berilmaydi).
// requiresFault: bu sabab uchun nosozlik turi kiritilishi va davom ettirishda yechim yozilishi shart.
func (s *Service) stopReason(ctx context.Context, tx pgx.Tx, reasonID int64, note string) (requiresFault bool, oe *OpError) {
	var active, system, needNote bool
	err := tx.QueryRow(ctx, `SELECT is_active, is_system, comment_required, requires_fault FROM downtime_reasons WHERE id = $1`, reasonID).Scan(&active, &system, &needNote, &requiresFault)
	if err != nil || !active || system {
		return false, badReq("To'xtalish sababini tanlang")
	}
	if needNote && strings.TrimSpace(note) == "" {
		return false, badReq("Bu sabab uchun izoh majburiy")
	}
	return requiresFault, nil
}

// FaultInput operator tanlagan (ID) yoki yangi kiritgan (Name) nosozlik turi.
type FaultInput struct {
	ID   int64
	Name string
}

// resolveFault nosozlik turini aniqlaydi: id bo'yicha mavjudini oladi yoki nomi bo'yicha topadi/yaratadi
// (katta-kichik harfga e'tiborsiz; oldin kiritilgan bo'lsa o'shani ishlatadi).
func (s *Service) resolveFault(ctx context.Context, tx pgx.Tx, userID int64, in FaultInput) (*int64, *OpError) {
	name := strings.Join(strings.Fields(in.Name), " ")
	if in.ID > 0 {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT is_active FROM fault_types WHERE id = $1`, in.ID).Scan(&active); err != nil || !active {
			return nil, badReq("Nosozlik turi topilmadi")
		}
		return &in.ID, nil
	}
	if name == "" {
		return nil, badReq("Nosozlik turini tanlang yoki yangisini kiriting")
	}
	if n := len([]rune(name)); n < 3 || n > 120 {
		return nil, badReq("Nosozlik nomi 3 dan 120 belgigacha bo'lishi kerak")
	}
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO fault_types (name, created_by) VALUES ($1, $2)
		ON CONFLICT (lower(name)) DO UPDATE SET is_active = TRUE RETURNING id`, name, userID).Scan(&id)
	if err != nil {
		return nil, internalErr(err)
	}
	return &id, nil
}

// faultFor sabab nosozlik talab qilsa nosozlik turini aniqlaydi (talab qilmasa nil).
func (s *Service) faultFor(ctx context.Context, tx pgx.Tx, userID int64, requires bool, in FaultInput) (*int64, *OpError) {
	if !requires {
		return nil, nil
	}
	return s.resolveFault(ctx, tx, userID, in)
}

// closeWithResolution ochiq to'xtalishni yopadi; nosozlik talab qiladigan to'xtalish uchun bartaraf etilgan yechim majburiy.
func (s *Service) closeWithResolution(ctx context.Context, tx pgx.Tx, st *Status, at time.Time, applyMin bool, userID int64, resolution string) *OpError {
	var id int64
	var requires bool
	err := tx.QueryRow(ctx, `SELECT d.id, r.requires_fault FROM downtimes d JOIN downtime_reasons r ON r.id = d.reason_id
		WHERE d.line_id = $1 AND d.ended_at IS NULL`, st.LineID).Scan(&id, &requires)
	if err == nil {
		resolution = strings.TrimSpace(resolution)
		if requires && len([]rune(resolution)) < 3 {
			return opErr(400, "RESOLUTION_REQUIRED", "Nosozlik qanday bartaraf etilganini yozing")
		}
		if resolution != "" {
			if _, err := tx.Exec(ctx, `UPDATE downtimes SET resolution = $2, resolved_by = $3 WHERE id = $1`, id, resolution, userID); err != nil {
				return internalErr(err)
			}
		}
	} else if err != pgx.ErrNoRows {
		return internalErr(err)
	}
	return s.wrap(closeDowntime(ctx, tx, st, at, applyMin))
}

func (s *Service) access(ctx context.Context, userID, lineID int64) *OpError {
	ok, err := s.userHasLine(ctx, s.DB, userID, lineID)
	if err != nil {
		return opErr(500, "INTERNAL", "Ichki xato")
	}
	if !ok {
		return forbidden("Sizda bu liniyaga ruxsat yo'q")
	}
	return nil
}

func (s *Service) audit(ctx context.Context, tx pgx.Tx, userID int64, action string, lineID int64, details string) {
	_, _ = tx.Exec(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, new_value) VALUES ($1, $2, 'line', $3, to_jsonb($4::text))`,
		userID, action, fmt.Sprint(lineID), details)
}

// ---- seans ----

// StartSession operator liniyaga kiradi. Allaqachon o'z seansi ochiq bo'lsa, unga qaytadi (resumed=true).
func (s *Service) StartSession(ctx context.Context, userID, lineID int64) (resumed bool, err error) {
	if oe := s.access(ctx, userID, lineID); oe != nil {
		return false, oe
	}
	err = s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if st.SessionID != nil {
			if st.OperatorID != nil && *st.OperatorID == userID {
				resumed = true
				return nil
			}
			name := ""
			if st.OperatorID != nil {
				name = s.operatorName(ctx, tx, *st.OperatorID)
			}
			return conflict("LINE_BUSY", fmt.Sprintf("Liniyada %s ishlayapti", name))
		}
		if st.State == StateHandover || st.State == StateShiftEnd {
			return conflict("ACCEPT_REQUIRED", "Liniya qabul qilishni kutmoqda")
		}
		at := s.now()
		var sid int64
		if err := tx.QueryRow(ctx, `INSERT INTO line_sessions (line_id, operator_id, started_at) VALUES ($1, $2, $3) RETURNING id`, lineID, userID, at).Scan(&sid); err != nil {
			return internalErr(err)
		}
		if err := s.transition(ctx, tx, st, StateWaiting, nil, nil, &sid, &userID, at); err != nil {
			return internalErr(err)
		}
		return nil
	})
	return resumed, err
}

// FinishSession "Ishni yakunlash": faol run va to'xtalish yopiladi, seans tugaydi, liniya operatorsiz qoladi.
func (s *Service) FinishSession(ctx context.Context, userID, lineID int64) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		at := s.now()
		if err := closeDowntime(ctx, tx, st, at, false); err != nil {
			return internalErr(err)
		}
		if st.RunID != nil {
			if err := closeRun(ctx, tx, *st.RunID, "operator", false, at); err != nil {
				return internalErr(err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE line_sessions SET ended_at = $2, end_reason = 'finish' WHERE id = $1`, *st.SessionID, at); err != nil {
			return internalErr(err)
		}
		if err := s.transition(ctx, tx, st, StateNoOperator, nil, nil, nil, nil, at); err != nil {
			return internalErr(err)
		}
		return nil
	})
}

// ---- run ----

// StartRun tanlangan reja qatori bo'yicha run boshlaydi; boshqa run ishlayotgan bo'lsa, almashtiradi
// (sababsiz, oraliq to'xtalishsiz: modellar orasida vaqt yo'qolmaydi).
func (s *Service) StartRun(ctx context.Context, userID, lineID, itemID int64, expectVersion int, resolution string) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		at := s.now()
		it, _, oe, _, err := s.checkPlanItem(ctx, tx, lineID, itemID, expectVersion, at)
		if err != nil {
			return internalErr(err)
		}
		if oe != nil {
			return oe
		}
		if st.State == StateRunning && st.RunID != nil {
			var cur int64
			if err := tx.QueryRow(ctx, `SELECT plan_item_id FROM runs WHERE id = $1`, *st.RunID).Scan(&cur); err == nil && cur == itemID {
				return conflict("ALREADY_RUNNING", "Bu model allaqachon ishlayapti")
			}
		}
		if it.Fact+it.Pending >= it.Planned && !it.AllowOver {
			return conflict("PLAN_DONE", fmt.Sprintf("Smena rejasi bajarildi (reja: %d, fakt: %d)", it.Planned, it.Fact))
		}
		if st.State == StateStopped {
			if oe := s.closeWithResolution(ctx, tx, st, at, true, userID, resolution); oe != nil {
				return oe
			}
		}
		if st.RunID != nil {
			if err := closeRun(ctx, tx, *st.RunID, "operator", false, at); err != nil {
				return internalErr(err)
			}
		}
		var runID int64
		if err := tx.QueryRow(ctx, `INSERT INTO runs (plan_item_id, line_id, session_id, started_at) VALUES ($1, $2, $3, $4) RETURNING id`,
			itemID, lineID, *st.SessionID, at).Scan(&runID); err != nil {
			return internalErr(err)
		}
		if err := s.transition(ctx, tx, st, StateRunning, nil, &runID, st.SessionID, st.OperatorID, at); err != nil {
			return internalErr(err)
		}
		return nil
	})
}

// FinishRun "Tugatish": run yopiladi va operator darhol to'xtalish sababini ko'rsatadi (4.3).
func (s *Service) FinishRun(ctx context.Context, userID, lineID, reasonID int64, note string, fault FaultInput) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		if st.State != StateRunning || st.RunID == nil {
			return conflict("NOT_RUNNING", "Hozir ishlayotgan model yo'q")
		}
		needFault, oe := s.stopReason(ctx, tx, reasonID, note)
		if oe != nil {
			return oe
		}
		faultID, oe := s.faultFor(ctx, tx, userID, needFault, fault)
		if oe != nil {
			return oe
		}
		at := s.now()
		if err := closeRun(ctx, tx, *st.RunID, "operator", false, at); err != nil {
			return internalErr(err)
		}
		st.RunID = nil
		if err := openDowntimeFault(ctx, tx, st, reasonID, faultID, strings.TrimSpace(note), "operator", at); err != nil {
			return internalErr(err)
		}
		if err := s.transition(ctx, tx, st, StateStopped, &reasonID, nil, st.SessionID, st.OperatorID, at); err != nil {
			return internalErr(err)
		}
		return nil
	})
}

// ---- to'xtalish ----

func (s *Service) StartDowntime(ctx context.Context, userID, lineID, reasonID int64, note string, fault FaultInput) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		if st.State != StateRunning && st.State != StateWaiting {
			return conflict("ALREADY_STOPPED", "Liniya allaqachon to'xtagan")
		}
		needFault, oe := s.stopReason(ctx, tx, reasonID, note)
		if oe != nil {
			return oe
		}
		faultID, oe := s.faultFor(ctx, tx, userID, needFault, fault)
		if oe != nil {
			return oe
		}
		at := s.now()
		if err := openDowntimeFault(ctx, tx, st, reasonID, faultID, strings.TrimSpace(note), "operator", at); err != nil {
			return internalErr(err)
		}
		return s.wrap(s.transition(ctx, tx, st, StateStopped, &reasonID, st.RunID, st.SessionID, st.OperatorID, at))
	})
}

// ChangeDowntimeReason to'xtalish davomida sababni almashtiradi: eski interval eski sabab bilan yopiladi,
// yangisi yangi sabab bilan ochiladi (9.1).
func (s *Service) ChangeDowntimeReason(ctx context.Context, userID, lineID, reasonID int64, note string, fault FaultInput, resolution string) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		if st.State != StateStopped {
			return conflict("NOT_STOPPED", "Liniya to'xtagan emas")
		}
		needFault, oe := s.stopReason(ctx, tx, reasonID, note)
		if oe != nil {
			return oe
		}
		faultID, oe := s.faultFor(ctx, tx, userID, needFault, fault)
		if oe != nil {
			return oe
		}
		at := s.now()
		if oe := s.closeWithResolution(ctx, tx, st, at, false, userID, resolution); oe != nil {
			return oe
		}
		if err := openDowntimeFault(ctx, tx, st, reasonID, faultID, strings.TrimSpace(note), "operator", at); err != nil {
			return internalErr(err)
		}
		return s.wrap(s.transition(ctx, tx, st, StateStopped, &reasonID, st.RunID, st.SessionID, st.OperatorID, at))
	})
}

// Resume "Davom ettirish": to'xtalish yopiladi; run bor bo'lsa Ishlayapti, bo'lmasa Boshlanmagan.
func (s *Service) Resume(ctx context.Context, userID, lineID int64, resolution string) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		if st.State != StateStopped {
			return conflict("NOT_STOPPED", "Liniya to'xtagan emas")
		}
		at := s.now()
		if oe := s.closeWithResolution(ctx, tx, st, at, true, userID, resolution); oe != nil {
			return oe
		}
		next := StateWaiting
		if st.RunID != nil {
			next = StateRunning
		}
		return s.wrap(s.transition(ctx, tx, st, next, nil, st.RunID, st.SessionID, st.OperatorID, at))
	})
}

func internalErr(err error) *OpError {
	return &OpError{Status: 500, Code: "INTERNAL", Message: "Ichki xato yuz berdi", Data: err.Error()}
}

func (s *Service) wrap(err error) *OpError {
	if err != nil {
		return internalErr(err)
	}
	return nil
}
