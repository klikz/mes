package opflow

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type RunInfo struct {
	ID        int64     `json:"id"`
	Item      *PlanItem `json:"item"`
	StartedAt time.Time `json:"started_at"`
}

type DowntimeInfo struct {
	ID        int64     `json:"id"`
	ReasonID  int64     `json:"reason_id"`
	Reason    string    `json:"reason"`
	Category  string    `json:"category"`
	Kind      string    `json:"kind"`
	Source    string    `json:"source"`
	Note      string    `json:"note"`
	StartedAt time.Time `json:"started_at"`

	// Nosozlik (uskuna to'xtalishi): davom ettirishda yechim yozilishi shart; avval qo'llangan yechimlar tavsiya sifatida
	RequiresFault bool       `json:"requires_fault"`
	FaultID       *int64     `json:"fault_id"`
	Fault         string     `json:"fault"`
	Solutions     []Solution `json:"solutions"`
}

type PrinterInfo struct {
	ID       int64  `json:"id"`
	Printer  string `json:"printer_name"`
	Template string `json:"template_name"`
	Language string `json:"print_language"`
}

// Snapshot operator ekrani uchun liniyaning to'liq holati.
type Snapshot struct {
	ServerTime time.Time     `json:"server_time"`
	Line       any           `json:"line"`
	State      string        `json:"state"`
	StateSince time.Time     `json:"state_since"`
	Session    any           `json:"session"`
	Mine       bool          `json:"mine"`
	Run        *RunInfo      `json:"run"`
	Downtime   *DowntimeInfo `json:"downtime"`
	Shift      *ShiftInfo    `json:"shift"`
	PlanStatus string        `json:"plan_status"` // ok | no_shift | not_locked
	Plan       []PlanItem    `json:"plan"`
	Printers   []PrinterInfo `json:"printers"`
	Recent     []RecentLabel `json:"recent_labels"`
	BatchMax   int           `json:"print_batch_max"`
	Job        *PrintJob     `json:"job"`
	Accept     *HandoverInfo `json:"accept"`
}

// Snapshot liniya holatini o'qiydi (liniyaga ruxsati bor har qanday foydalanuvchi uchun).
func (s *Service) Snapshot(ctx context.Context, userID, lineID int64) (*Snapshot, error) {
	if oe := s.access(ctx, userID, lineID); oe != nil {
		return nil, oe
	}
	sn := &Snapshot{ServerTime: s.now(), BatchMax: s.BatchMax, Plan: []PlanItem{}, Printers: []PrinterInfo{}, Recent: []RecentLabel{}}
	var code, name string
	err := s.DB.QueryRow(ctx, `SELECT code, name FROM lines WHERE id = $1 AND is_active AND NOT is_archived`, lineID).Scan(&code, &name)
	if err == pgx.ErrNoRows {
		return nil, opErr(404, "LINE_NOT_FOUND", "Liniya topilmadi yoki faol emas")
	}
	if err != nil {
		return nil, err
	}
	sn.Line = map[string]any{"id": lineID, "code": code, "name": name}

	st := Status{LineID: lineID, State: StateNoOperator, ChangedAt: sn.ServerTime}
	err = s.DB.QueryRow(ctx, `SELECT state, run_id, session_id, operator_id, changed_at FROM line_status WHERE line_id = $1`, lineID).
		Scan(&st.State, &st.RunID, &st.SessionID, &st.OperatorID, &st.ChangedAt)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	sn.State, sn.StateSince = st.State, st.ChangedAt
	if st.OperatorID != nil {
		var started time.Time
		_ = s.DB.QueryRow(ctx, `SELECT started_at FROM line_sessions WHERE id = $1`, *st.SessionID).Scan(&started)
		sn.Session = map[string]any{"id": *st.SessionID, "operator_id": *st.OperatorID, "operator_name": s.operatorName(ctx, s.DB, *st.OperatorID), "started_at": started}
		sn.Mine = *st.OperatorID == userID
	}

	sh, err := s.CurrentShift(ctx, s.DB, sn.ServerTime)
	if err != nil {
		return nil, err
	}
	sn.Shift = sh
	if sn.Plan, sn.PlanStatus, err = s.PlanForShift(ctx, s.DB, lineID, sh); err != nil {
		return nil, err
	}

	if st.RunID != nil {
		var itemID int64
		var started time.Time
		if err := s.DB.QueryRow(ctx, `SELECT plan_item_id, started_at FROM runs WHERE id = $1`, *st.RunID).Scan(&itemID, &started); err == nil {
			it, err := scanPlanItem(s.DB.QueryRow(ctx, planItemSQL+` WHERE pi.id = $1`, itemID))
			if err == nil {
				sn.Run = &RunInfo{ID: *st.RunID, Item: it, StartedAt: started}
			}
		}
	}

	if st.State == StateStopped {
		var d DowntimeInfo
		var faultName *string
		err := s.DB.QueryRow(ctx, `
			SELECT d.id, d.reason_id, r.name, c.name, r.kind, d.source, d.note, d.started_at, r.requires_fault, d.fault_id, f.name
			FROM downtimes d JOIN downtime_reasons r ON r.id = d.reason_id JOIN downtime_categories c ON c.id = r.category_id
			LEFT JOIN fault_types f ON f.id = d.fault_id
			WHERE d.line_id = $1 AND d.ended_at IS NULL`, lineID).Scan(&d.ID, &d.ReasonID, &d.Reason, &d.Category, &d.Kind, &d.Source, &d.Note, &d.StartedAt, &d.RequiresFault, &d.FaultID, &faultName)
		d.Solutions = []Solution{}
		if faultName != nil {
			d.Fault = *faultName
		}
		if err == nil && d.FaultID != nil {
			d.Solutions = s.solutionsFor(ctx, s.DB, *d.FaultID, 5)
		}
		if err == nil {
			sn.Downtime = &d
		}
	}

	rows, err := s.DB.Query(ctx, `
		SELECT lp.id, lp.windows_printer_name, t.name, lp.print_language
		FROM line_printers lp JOIN label_templates t ON t.id = lp.label_template_id
		WHERE lp.line_id = $1 AND t.is_active ORDER BY lp.id`, lineID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p PrinterInfo
		if err := rows.Scan(&p.ID, &p.Printer, &p.Template, &p.Language); err != nil {
			rows.Close()
			return nil, err
		}
		sn.Printers = append(sn.Printers, p)
	}
	rows.Close()

	if sn.Recent, err = s.RecentLabels(ctx, s.DB, lineID, sh); err != nil {
		return nil, err
	}
	sn.Job = s.ActiveJob(lineID)
	if sn.Accept, err = s.AcceptInfo(ctx, s.DB, lineID, st.State, &st); err != nil {
		return nil, err
	}
	return sn, nil
}
