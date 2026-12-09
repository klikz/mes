package opflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// HandoverInfo qabul qilish dialogi uchun ma'lumot (topshirish yoki smena tugashi).
type HandoverInfo struct {
	Kind             string    `json:"kind"` // handover | shift_end
	HandoverID       int64     `json:"handover_id,omitempty"`
	FromOperator     string    `json:"from_operator"`
	FromOperatorID   int64     `json:"from_operator_id"`
	Since            time.Time `json:"since"`
	EquipmentStatus  string    `json:"equipment_status,omitempty"` // ok | problem
	ProblemNote      string    `json:"problem_note,omitempty"`
	Note             string    `json:"note,omitempty"`
	PrintedInSession int       `json:"printed_in_session"`
	Product          string    `json:"product,omitempty"`
	CanAccept        bool      `json:"can_accept"`
	Rejections       []string  `json:"rejections,omitempty"`
}

func (s *Service) systemReasonID(ctx context.Context, tx pgx.Tx, key string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM downtime_reasons WHERE system_key = $1`, key).Scan(&id)
	return id, err
}

type handoverRow struct {
	ID          int64
	FromSession int64
	Equipment   string
	ProblemNote string
	Note        string
	StartedAt   time.Time
	PrevState   string
	PrevReason  *int64
	PrevNote    string
	PrevRun     *int64
	PrevFault   *int64
}

func lockPendingHandover(ctx context.Context, tx pgx.Tx, lineID int64) (*handoverRow, error) {
	var h handoverRow
	var prevState *string
	err := tx.QueryRow(ctx, `
		SELECT id, from_session_id, equipment_status, problem_note, note, started_at, prev_state, prev_reason_id, prev_note, prev_run_id, prev_fault_id
		FROM handovers WHERE line_id = $1 AND status = 'pending' FOR UPDATE`, lineID).
		Scan(&h.ID, &h.FromSession, &h.Equipment, &h.ProblemNote, &h.Note, &h.StartedAt, &prevState, &h.PrevReason, &h.PrevNote, &h.PrevRun, &h.PrevFault)
	if err != nil {
		return nil, err
	}
	if prevState != nil {
		h.PrevState = *prevState
	}
	return &h, nil
}

type HandoverStart struct {
	LineID      int64
	Equipment   string // ok | problem
	ProblemNote string
	Note        string
}

// StartHandover chiquvchi operator topshirishni boshlaydi: liniya "Topshirish kutilmoqda" holatiga o'tadi,
// chop etish bloklanadi, "Topshirish" (uskuna muammosi bo'lsa "Uskuna muammosi") to'xtalishi ochiladi.
func (s *Service) StartHandover(ctx context.Context, userID int64, req HandoverStart) error {
	if req.Equipment != "ok" && req.Equipment != "problem" {
		return badReq("Uskuna holati 'ok' yoki 'problem' bo'lishi kerak")
	}
	req.ProblemNote, req.Note = strings.TrimSpace(req.ProblemNote), strings.TrimSpace(req.Note)
	if req.Equipment == "problem" && req.ProblemNote == "" {
		return badReq("Uskuna muammosining izohini yozing")
	}
	return s.withLine(ctx, req.LineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		at := s.now()
		var prevReason, prevFault *int64
		var prevNote string
		if st.State == StateStopped {
			var rid int64
			if err := tx.QueryRow(ctx, `SELECT reason_id, note, fault_id FROM downtimes WHERE line_id = $1 AND ended_at IS NULL`, req.LineID).Scan(&rid, &prevNote, &prevFault); err == nil {
				prevReason = &rid
			}
			if err := closeDowntime(ctx, tx, st, at, false); err != nil {
				return internalErr(err)
			}
		}
		var hid int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO handovers (line_id, from_session_id, equipment_status, problem_note, note, started_at, prev_state, prev_reason_id, prev_note, prev_run_id, prev_fault_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
			req.LineID, *st.SessionID, req.Equipment, req.ProblemNote, req.Note, at, st.State, prevReason, prevNote, st.RunID, prevFault).Scan(&hid); err != nil {
			return internalErr(err)
		}
		if req.Equipment == "problem" {
			_, _ = tx.Exec(ctx, `INSERT INTO handover_events (handover_id, at, user_id, kind, note) VALUES ($1, $2, $3, 'problem_set', $4)`, hid, at, userID, req.ProblemNote)
		}
		return s.openHandoverDowntime(ctx, tx, st, req.Equipment, at)
	})
}

// openHandoverDowntime topshirish to'xtalishini (muammo bo'lsa "Uskuna muammosi") ochadi va holatni o'zgartiradi.
func (s *Service) openHandoverDowntime(ctx context.Context, tx pgx.Tx, st *Status, equipment string, at time.Time) *OpError {
	key := "handover"
	if equipment == "problem" {
		key = "equipment_problem"
	}
	rid, err := s.systemReasonID(ctx, tx, key)
	if err != nil {
		return internalErr(err)
	}
	if err := openDowntime(ctx, tx, st, rid, "", "handover", at); err != nil {
		return internalErr(err)
	}
	return s.wrap(s.transition(ctx, tx, st, StateHandover, &rid, st.RunID, st.SessionID, st.OperatorID, at))
}

// SetEquipment uskuna holatini o'zgartiradi (chiquvchi operator yoki majburiy: handover.force huquqi).
func (s *Service) SetEquipment(ctx context.Context, actorID, lineID int64, equipment, note string, force bool) error {
	if equipment != "ok" && equipment != "problem" {
		return badReq("Uskuna holati 'ok' yoki 'problem' bo'lishi kerak")
	}
	note = strings.TrimSpace(note)
	if equipment == "problem" && note == "" {
		return badReq("Uskuna muammosining izohini yozing")
	}
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if st.State != StateHandover {
			return conflict("NOT_PENDING", "Topshirish kutilmayapti")
		}
		if !force {
			if oe := ownerOnly(st, actorID); oe != nil {
				return oe
			}
		}
		h, err := lockPendingHandover(ctx, tx, lineID)
		if err != nil {
			return internalErr(err)
		}
		at := s.now()
		kind := "problem_set"
		if equipment == "ok" {
			kind = "problem_resolved"
		}
		prob := h.ProblemNote
		if equipment == "problem" {
			prob = note
		}
		if _, err := tx.Exec(ctx, `UPDATE handovers SET equipment_status = $2, problem_note = $3 WHERE id = $1`, h.ID, equipment, prob); err != nil {
			return internalErr(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO handover_events (handover_id, at, user_id, kind, note) VALUES ($1, $2, $3, $4, $5)`, h.ID, at, actorID, kind, note); err != nil {
			return internalErr(err)
		}
		if equipment == h.Equipment {
			return nil
		}
		// sabab almashadi: "Topshirish" <-> "Uskuna muammosi" (hisobotda vaqt to'g'ri guruhga tushadi)
		if err := closeDowntime(ctx, tx, st, at, false); err != nil {
			return internalErr(err)
		}
		return s.openHandoverDowntime(ctx, tx, st, equipment, at)
	})
}

// restoreAfterHandover topshirishdan oldingi holatga qaytaradi: to'xtagan bo'lsa o'sha sabab bilan,
// run bo'lsa Ishlayapti, aks holda Boshlanmagan. sessionID/operatorID — qaytgandan keyingi egasi.
func (s *Service) restoreAfterHandover(ctx context.Context, tx pgx.Tx, st *Status, h *handoverRow, sessionID, operatorID int64, at time.Time) *OpError {
	if err := closeDowntime(ctx, tx, st, at, false); err != nil {
		return internalErr(err)
	}
	st.SessionID, st.OperatorID = &sessionID, &operatorID
	switch {
	case h.PrevState == StateStopped && h.PrevReason != nil:
		if err := openDowntimeFault(ctx, tx, st, *h.PrevReason, h.PrevFault, h.PrevNote, "operator", at); err != nil {
			return internalErr(err)
		}
		return s.wrap(s.transition(ctx, tx, st, StateStopped, h.PrevReason, st.RunID, &sessionID, &operatorID, at))
	case st.RunID != nil:
		return s.wrap(s.transition(ctx, tx, st, StateRunning, nil, st.RunID, &sessionID, &operatorID, at))
	default:
		return s.wrap(s.transition(ctx, tx, st, StateWaiting, nil, nil, &sessionID, &operatorID, at))
	}
}

// CancelHandover topshirishni bekor qiladi (chiquvchi operator xato bosgan yoki rahbar); avvalgi holat tiklanadi.
func (s *Service) CancelHandover(ctx context.Context, actorID, lineID int64, force bool, note string) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if st.State != StateHandover {
			return conflict("NOT_PENDING", "Topshirish kutilmayapti")
		}
		if !force {
			if oe := ownerOnly(st, actorID); oe != nil {
				return oe
			}
		}
		h, err := lockPendingHandover(ctx, tx, lineID)
		if err != nil {
			return internalErr(err)
		}
		at := s.now()
		status := "cancelled"
		if force {
			status = "forced"
		}
		if _, err := tx.Exec(ctx, `UPDATE handovers SET status = $2, closed_at = $3, closed_by = $4 WHERE id = $1`, h.ID, status, at, actorID); err != nil {
			return internalErr(err)
		}
		_, _ = tx.Exec(ctx, `INSERT INTO handover_events (handover_id, at, user_id, kind, note) VALUES ($1, $2, $3, 'comment', $4)`, h.ID, at, actorID, "bekor qilindi: "+note)
		if oe := s.restoreAfterHandover(ctx, tx, st, h, *st.SessionID, *st.OperatorID, at); oe != nil {
			return oe
		}
		if force {
			s.audit(ctx, tx, actorID, "handover.force_cancel", lineID, note)
		}
		return nil
	})
}

// RejectHandover qabul qiluvchi topshirishni izoh bilan rad etadi; topshirish kutilayotgan holatda qoladi.
func (s *Service) RejectHandover(ctx context.Context, userID, lineID int64, note string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		return badReq("Rad etish sababini yozing")
	}
	if oe := s.access(ctx, userID, lineID); oe != nil {
		return oe
	}
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if st.State != StateHandover {
			return conflict("NOT_PENDING", "Topshirish kutilmayapti")
		}
		h, err := lockPendingHandover(ctx, tx, lineID)
		if err != nil {
			return internalErr(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO handover_events (handover_id, at, user_id, kind, note) VALUES ($1, $2, $3, 'rejected', $4)`, h.ID, s.now(), userID, note)
		return s.wrap(err)
	})
}

// Accept qabul qiluvchi (login/parol tekshirilgan) liniyani qabul qiladi: topshirish yoki smena almashinuvi.
func (s *Service) Accept(ctx context.Context, userID, lineID int64) error {
	if oe := s.access(ctx, userID, lineID); oe != nil {
		return oe
	}
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		at := s.now()
		switch st.State {
		case StateShiftEnd:
			if err := closeDowntime(ctx, tx, st, at, false); err != nil {
				return internalErr(err)
			}
			var sid int64
			if err := tx.QueryRow(ctx, `INSERT INTO line_sessions (line_id, operator_id, started_at) VALUES ($1, $2, $3) RETURNING id`, lineID, userID, at).Scan(&sid); err != nil {
				return internalErr(err)
			}
			return s.wrap(s.transition(ctx, tx, st, StateWaiting, nil, nil, &sid, &userID, at))
		case StateHandover:
			h, err := lockPendingHandover(ctx, tx, lineID)
			if err != nil {
				return internalErr(err)
			}
			if h.Equipment == "problem" {
				e := conflict("EQUIPMENT_PROBLEM", "Uskunada muammo bor: qabul qilib bo'lmaydi")
				e.Data = map[string]any{"problem_note": h.ProblemNote}
				return e
			}
			if st.OperatorID != nil && *st.OperatorID == userID {
				return conflict("SELF_HANDOVER", "O'zingizga topshirib bo'lmaydi")
			}
			if _, err := tx.Exec(ctx, `UPDATE line_sessions SET ended_at = $2, end_reason = 'handover' WHERE id = $1`, h.FromSession, at); err != nil {
				return internalErr(err)
			}
			var sid int64
			if err := tx.QueryRow(ctx, `INSERT INTO line_sessions (line_id, operator_id, started_at) VALUES ($1, $2, $3) RETURNING id`, lineID, userID, at).Scan(&sid); err != nil {
				return internalErr(err)
			}
			if _, err := tx.Exec(ctx, `UPDATE handovers SET status = 'accepted', to_session_id = $2, closed_at = $3, closed_by = $4 WHERE id = $1`, h.ID, sid, at, userID); err != nil {
				return internalErr(err)
			}
			return s.restoreAfterHandover(ctx, tx, st, h, sid, userID, at)
		default:
			return conflict("NOT_PENDING", "Liniya qabul qilishni kutmayapti")
		}
	})
}

// ForceClose rahbar liniyani majburan yopadi: run/to'xtalish/seans yopiladi, liniya Operatorsiz (handover.force).
func (s *Service) ForceClose(ctx context.Context, actorID, lineID int64, note string) error {
	return s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if st.State == StateNoOperator {
			return conflict("NO_OPERATOR", "Liniya allaqachon operatorsiz")
		}
		at := s.now()
		if st.State == StateHandover {
			if h, err := lockPendingHandover(ctx, tx, lineID); err == nil {
				_, _ = tx.Exec(ctx, `UPDATE handovers SET status = 'forced', closed_at = $2, closed_by = $3 WHERE id = $1`, h.ID, at, actorID)
				_, _ = tx.Exec(ctx, `INSERT INTO handover_events (handover_id, at, user_id, kind, note) VALUES ($1, $2, $3, 'comment', $4)`, h.ID, at, actorID, "majburan yopildi: "+note)
			}
		}
		if err := closeDowntime(ctx, tx, st, at, false); err != nil {
			return internalErr(err)
		}
		if st.RunID != nil {
			if err := closeRun(ctx, tx, *st.RunID, "forced", false, at); err != nil {
				return internalErr(err)
			}
		}
		if st.SessionID != nil {
			if _, err := tx.Exec(ctx, `UPDATE line_sessions SET ended_at = $2, end_reason = 'forced' WHERE id = $1 AND ended_at IS NULL`, *st.SessionID, at); err != nil {
				return internalErr(err)
			}
		}
		if err := s.transition(ctx, tx, st, StateNoOperator, nil, nil, nil, nil, at); err != nil {
			return internalErr(err)
		}
		s.audit(ctx, tx, actorID, "line.force_close", lineID, note)
		return nil
	})
}

// AcceptInfo qabul qilish dialogi uchun ma'lumot (liniya topshirish yoki smena almashinuvini kutayotgan bo'lsa).
func (s *Service) AcceptInfo(ctx context.Context, q queryer, lineID int64, state string, st *Status) (*HandoverInfo, error) {
	switch state {
	case StateHandover:
		info := &HandoverInfo{Kind: "handover", CanAccept: true}
		var fromSess int64
		err := q.QueryRow(ctx, `
			SELECT id, from_session_id, equipment_status, problem_note, note, started_at FROM handovers WHERE line_id = $1 AND status = 'pending'`, lineID).
			Scan(&info.HandoverID, &fromSess, &info.EquipmentStatus, &info.ProblemNote, &info.Note, &info.Since)
		if err != nil {
			return nil, err
		}
		var started time.Time
		if err := q.QueryRow(ctx, `SELECT operator_id, started_at FROM line_sessions WHERE id = $1`, fromSess).Scan(&info.FromOperatorID, &started); err != nil {
			return nil, err
		}
		info.FromOperator = s.operatorName(ctx, q, info.FromOperatorID)
		_ = q.QueryRow(ctx, `SELECT count(*) FROM labels WHERE line_id = $1 AND operator_id = $2 AND status = 'printed' AND created_at >= $3`, lineID, info.FromOperatorID, started).Scan(&info.PrintedInSession)
		if st != nil && st.RunID != nil {
			_ = q.QueryRow(ctx, `SELECT p.name FROM runs r JOIN plan_items pi ON pi.id = r.plan_item_id JOIN products p ON p.id = pi.product_id WHERE r.id = $1`, *st.RunID).Scan(&info.Product)
		}
		if info.EquipmentStatus == "problem" {
			info.CanAccept = false
			info.Rejections = append(info.Rejections, "Uskunada muammo bor: "+info.ProblemNote)
		}
		return info, nil
	case StateShiftEnd:
		info := &HandoverInfo{Kind: "shift_end", CanAccept: true}
		err := q.QueryRow(ctx, `SELECT operator_id, ended_at FROM line_sessions WHERE line_id = $1 AND ended_at IS NOT NULL ORDER BY id DESC LIMIT 1`, lineID).Scan(&info.FromOperatorID, &info.Since)
		if err == nil {
			info.FromOperator = s.operatorName(ctx, q, info.FromOperatorID)
		} else if err != pgx.ErrNoRows {
			return nil, err
		}
		return info, nil
	}
	return nil, nil
}

// PublicState telefon ekrani uchun (tokensiz): liniya holati va qabul qilish dialogi ma'lumoti.
func (s *Service) PublicState(ctx context.Context, lineID int64) (map[string]any, error) {
	var code, name string
	err := s.DB.QueryRow(ctx, `SELECT code, name FROM lines WHERE id = $1 AND is_active AND NOT is_archived`, lineID).Scan(&code, &name)
	if err == pgx.ErrNoRows {
		return nil, opErr(404, "LINE_NOT_FOUND", "Liniya topilmadi yoki faol emas")
	}
	if err != nil {
		return nil, err
	}
	st := Status{LineID: lineID, State: StateNoOperator}
	err = s.DB.QueryRow(ctx, `SELECT state, run_id, session_id, operator_id, changed_at FROM line_status WHERE line_id = $1`, lineID).
		Scan(&st.State, &st.RunID, &st.SessionID, &st.OperatorID, &st.ChangedAt)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	info, err := s.AcceptInfo(ctx, s.DB, lineID, st.State, &st)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"line": map[string]any{"id": lineID, "code": code, "name": name}, "state": st.State, "state_since": st.ChangedAt, "accept": info, "server_time": s.now()}
	if st.OperatorID != nil {
		out["operator"] = s.operatorName(ctx, s.DB, *st.OperatorID)
	}
	return out, nil
}

var _ = fmt.Sprint
