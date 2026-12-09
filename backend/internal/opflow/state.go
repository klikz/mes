// Package opflow operator jarayoni (REJA.md 4): liniya seansi, run, to'xtalish va chop etish.
// Liniya holati serverda saqlanadi; har bir o'zgarish line_state_events'ga (4.6) bir tranzaksiyada yoziladi.
package opflow

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"mes/internal/printsvc"
)

// Holatlar (line_state_events.state).
const (
	StateNoOperator = "no_operator"
	StateWaiting    = "waiting" // operator kirgan, hali boshlamagan ("Boshlanmagan")
	StateRunning    = "running"
	StateStopped    = "stopped"
	StateHandover   = "handover"
	StateShiftEnd   = "shift_end"
)

type Service struct {
	DB       *pgxpool.Pool
	Loc      *time.Location
	Log      zerolog.Logger
	Print    *printsvc.Service
	BatchMax int

	jobs *jobStore

	// Notify liniya holati o'zgargandan keyin chaqiriladi (jonli panel uchun); nil bo'lishi mumkin.
	Notify func()

	// onlyLines bo'sh bo'lmasa, scheduler/tiklash faqat shu liniyalarga qo'llanadi (testlar uchun).
	onlyLines []int64
}

func New(db *pgxpool.Pool, loc *time.Location, log zerolog.Logger, ps *printsvc.Service, batchMax int) *Service {
	if batchMax <= 0 {
		batchMax = 50
	}
	return &Service{DB: db, Loc: loc, Log: log, Print: ps, BatchMax: batchMax, jobs: newJobStore()}
}

// OpError mijozga qaytariladigan biznes xatosi.
type OpError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"error"`
	Data    any    `json:"data,omitempty"`
}

func (e *OpError) Error() string { return e.Message }

func opErr(status int, code, msg string) *OpError {
	return &OpError{Status: status, Code: code, Message: msg}
}
func conflict(code, msg string) *OpError { return opErr(http.StatusConflict, code, msg) }
func forbidden(msg string) *OpError      { return opErr(http.StatusForbidden, "FORBIDDEN", msg) }
func badReq(msg string) *OpError         { return opErr(http.StatusBadRequest, "BAD_REQUEST", msg) }

func ptr[T any](v T) *T { return &v }

// Status liniyaning joriy holati (line_status).
type Status struct {
	LineID     int64
	State      string
	RunID      *int64
	SessionID  *int64
	OperatorID *int64
	ChangedAt  time.Time
}

// lockLine liniya holati qatorini yaratadi (bo'lmasa) va qulflaydi: bir liniyadagi amallar ketma-ket bajariladi.
func (s *Service) lockLine(ctx context.Context, tx pgx.Tx, lineID int64) (*Status, *OpError, error) {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM lines WHERE id = $1 AND is_active AND NOT is_archived)`, lineID).Scan(&ok); err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, opErr(http.StatusNotFound, "LINE_NOT_FOUND", "Liniya topilmadi yoki faol emas"), nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO line_status (line_id) VALUES ($1) ON CONFLICT DO NOTHING`, lineID); err != nil {
		return nil, nil, err
	}
	st := &Status{LineID: lineID}
	err := tx.QueryRow(ctx, `SELECT state, run_id, session_id, operator_id, changed_at FROM line_status WHERE line_id = $1 FOR UPDATE`, lineID).
		Scan(&st.State, &st.RunID, &st.SessionID, &st.OperatorID, &st.ChangedAt)
	return st, nil, err
}

// transition joriy holat davrini yopib, yangisini ochadi va line_status'ni yangilaydi.
func (s *Service) transition(ctx context.Context, tx pgx.Tx, st *Status, state string, reasonID, runID, sessionID, operatorID *int64, at time.Time) error {
	var closedAt *time.Time
	if err := tx.QueryRow(ctx,
		`UPDATE line_state_events SET ended_at = GREATEST($2, started_at) WHERE line_id = $1 AND ended_at IS NULL RETURNING ended_at`,
		st.LineID, at).Scan(&closedAt); err != nil && err != pgx.ErrNoRows {
		return err
	}
	if closedAt != nil {
		at = *closedAt
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO line_state_events (line_id, state, reason_id, run_id, session_id, started_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		st.LineID, state, reasonID, runID, sessionID, at); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE line_status SET state = $2, run_id = $3, session_id = $4, operator_id = $5, changed_at = $6 WHERE line_id = $1`,
		st.LineID, state, runID, sessionID, operatorID, at); err != nil {
		return err
	}
	st.State, st.RunID, st.SessionID, st.OperatorID, st.ChangedAt = state, runID, sessionID, operatorID, at
	return nil
}

// withLine liniyani qulflab, fn ni bitta tranzaksiyada bajaradi. fn ning *OpError qaytarishi tranzaksiyani
// bekor qiladi va xato sifatida qaytadi.
func (s *Service) withLine(ctx context.Context, lineID int64, fn func(tx pgx.Tx, st *Status) *OpError) error {
	var opErrOut *OpError
	err := func() error {
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		st, oe, err := s.lockLine(ctx, tx, lineID)
		if err != nil {
			return err
		}
		if oe != nil {
			opErrOut = oe
			return nil
		}
		if oe := fn(tx, st); oe != nil {
			opErrOut = oe
			return nil
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		if s.Notify != nil {
			s.Notify()
		}
		return nil
	}()
	if err != nil {
		return err
	}
	if opErrOut != nil {
		return opErrOut
	}
	return nil
}

func (s *Service) now() time.Time { return time.Now().In(s.Loc) }

// ownerOnly chaqiruvchi liniyaning faol seansi egasi ekanini tekshiradi (holatdan qat'i nazar).
func ownerOnly(st *Status, userID int64) *OpError {
	if st.SessionID == nil || st.OperatorID == nil {
		return conflict("NO_SESSION", "Liniyada faol seans yo'q")
	}
	if *st.OperatorID != userID {
		return conflict("NOT_OWNER", "Liniya boshqa operator nomida ochiq")
	}
	return nil
}

// requireOwner ownerOnly + topshirish kutilayotganda ishlash amallarini bloklaydi.
func requireOwner(st *Status, userID int64) *OpError {
	if oe := ownerOnly(st, userID); oe != nil {
		return oe
	}
	if st.State == StateHandover {
		return conflict("HANDOVER_PENDING", "Topshirish kutilmoqda: avval uni bekor qiling yoki qabul qilishini kuting")
	}
	return nil
}

// userHasLine foydalanuvchining liniyaga ruxsati (user_lines) bor-yo'qligi.
func (s *Service) userHasLine(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, userID, lineID int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_lines WHERE user_id = $1 AND line_id = $2)`, userID, lineID).Scan(&ok)
	return ok, err
}
