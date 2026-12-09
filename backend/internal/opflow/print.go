package opflow

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"mes/internal/printsvc"
)

// PrintJob fonda ketayotgan chop etish partiyasi (progress: "3 / 5").
type PrintJob struct {
	ID       string                 `json:"job_id"`
	LineID   int64                  `json:"line_id"`
	Total    int                    `json:"total"`
	Done     int                    `json:"done"`
	Printed  int                    `json:"printed"`
	Finished bool                   `json:"finished"`
	Error    string                 `json:"error,omitempty"`
	Labels   []printsvc.LabelResult `json:"labels"`
	userID   int64
	doneAt   time.Time
}

type jobStore struct {
	mu     sync.Mutex
	byID   map[string]*PrintJob
	byLine map[int64]*PrintJob
}

func newJobStore() *jobStore {
	return &jobStore{byID: map[string]*PrintJob{}, byLine: map[int64]*PrintJob{}}
}

func (js *jobStore) snapshot(j *PrintJob) PrintJob {
	c := *j
	c.Labels = append([]printsvc.LabelResult{}, j.Labels...)
	return c
}

// Active liniyadagi tugamagan partiya (bo'lsa).
func (js *jobStore) active(lineID int64) *PrintJob {
	js.mu.Lock()
	defer js.mu.Unlock()
	if j, ok := js.byLine[lineID]; ok && !j.Finished {
		c := js.snapshot(j)
		return &c
	}
	return nil
}

func (js *jobStore) get(id string) (*PrintJob, bool) {
	js.mu.Lock()
	defer js.mu.Unlock()
	js.gc()
	j, ok := js.byID[id]
	if !ok {
		return nil, false
	}
	c := js.snapshot(j)
	return &c, true
}

// gc tugagan eski partiyalarni tozalaydi (mutex ushlab turilgan holda chaqiriladi).
func (js *jobStore) gc() {
	for id, j := range js.byID {
		if j.Finished && time.Since(j.doneAt) > 30*time.Minute {
			delete(js.byID, id)
		}
	}
}

// ActiveJob liniyadagi faol chop etish partiyasi.
func (s *Service) ActiveJob(lineID int64) *PrintJob { return s.jobs.active(lineID) }

// Job partiya holati (faqat shu partiyani boshlagan operator ko'ra oladi).
func (s *Service) Job(userID int64, id string) (*PrintJob, *OpError) {
	j, ok := s.jobs.get(id)
	if !ok || j.userID != userID {
		return nil, opErr(404, "JOB_NOT_FOUND", "Chop etish topshirig'i topilmadi")
	}
	return j, nil
}

type PrintRequest struct {
	LineID      int64
	BindingID   int64
	Copies      int
	PlanVersion int // ilova ko'rgan reja versiyasi; <0 bo'lsa tekshirilmaydi
}

// StartPrint tekshiruvlardan so'ng chop etishni fonda boshlaydi va partiya identifikatorini qaytaradi.
// Reja o'zgargan bo'lsa label chop etilmaydi: run yopiladi (not_completed, plan_changed), liniya "Boshlanmagan"
// holatiga o'tadi va PLAN_CHANGED xatosi qaytariladi (REJA.md 3B).
func (s *Service) StartPrint(ctx context.Context, userID int64, req PrintRequest) (*PrintJob, error) {
	if oe := s.access(ctx, userID, req.LineID); oe != nil {
		return nil, oe
	}
	if req.Copies < 1 {
		return nil, badReq("Chop etish miqdori kamida 1 bo'lishi kerak")
	}
	if req.Copies > s.BatchMax {
		return nil, badReq(fmt.Sprintf("Bir martada ko'pi bilan %d ta label chop etish mumkin", s.BatchMax))
	}
	var planErr *OpError
	var runID, itemID int64
	var ps printsvc.Request
	err := s.withLine(ctx, req.LineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		if st.State != StateRunning || st.RunID == nil {
			return conflict("NOT_RUNNING", "Chop etish uchun avval modelni boshlang")
		}
		if s.jobs.active(req.LineID) != nil {
			return conflict("PRINT_BUSY", "Oldingi chop etish tugamagan")
		}
		var bindLine int64
		if err := tx.QueryRow(ctx, `SELECT line_id FROM line_printers WHERE id = $1`, req.BindingID).Scan(&bindLine); err != nil || bindLine != req.LineID {
			return badReq("Printer sozlanmagan yoki tanlangan bog'lama noto'g'ri")
		}
		runID = *st.RunID
		if err := tx.QueryRow(ctx, `SELECT plan_item_id FROM runs WHERE id = $1`, runID).Scan(&itemID); err != nil {
			return internalErr(err)
		}
		at := s.now()
		it, sh, oe, changed, err := s.checkPlanItem(ctx, tx, req.LineID, itemID, req.PlanVersion, at)
		if err != nil {
			return internalErr(err)
		}
		if oe != nil && changed {
			// reja o'zgargan: runni yopamiz va liniyani "Boshlanmagan" holatiga o'tkazamiz; tranzaksiya saqlanadi
			if err := closeRun(ctx, tx, runID, "plan_changed", true, at); err != nil {
				return internalErr(err)
			}
			if err := s.transition(ctx, tx, st, StateWaiting, nil, nil, st.SessionID, st.OperatorID, at); err != nil {
				return internalErr(err)
			}
			planErr = oe
			return nil
		}
		if oe != nil {
			return oe
		}
		if !it.AllowOver && it.Fact+it.Pending+req.Copies > it.Planned {
			rem := it.Planned - it.Fact - it.Pending
			if rem < 0 {
				rem = 0
			}
			e := conflict("PLAN_LIMIT", fmt.Sprintf("Reja chegarasi: qoldiq %d ta (so'ralgan %d)", rem, req.Copies))
			e.Data = map[string]any{"remaining": rem}
			return e
		}
		var opName, shiftName string
		opName = s.operatorName(ctx, tx, userID)
		if sh != nil {
			shiftName = sh.Name
		}
		ps = printsvc.Request{
			RunID: runID, LineID: req.LineID, ProductID: it.ProductID, OperatorID: userID, BindingID: req.BindingID,
			Copies: req.Copies, ShiftName: shiftName, OperatorName: opName, PlanNo: fmt.Sprint(itemID),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if planErr != nil {
		return nil, planErr
	}

	job := &PrintJob{ID: uuid.NewString(), LineID: req.LineID, Total: req.Copies, Labels: []printsvc.LabelResult{}, userID: userID}
	s.jobs.mu.Lock()
	s.jobs.byID[job.ID] = job
	s.jobs.byLine[req.LineID] = job
	s.jobs.mu.Unlock()

	ps.Guard = func(gctx context.Context) error {
		var state string
		var rid *int64
		if err := s.DB.QueryRow(gctx, `SELECT state, run_id FROM line_status WHERE line_id = $1`, req.LineID).Scan(&state, &rid); err != nil {
			return err
		}
		if state != StateRunning || rid == nil || *rid != runID {
			return fmt.Errorf("liniya holati o'zgardi: chop etish to'xtatildi")
		}
		return nil
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.Log.Error().Interface("panic", r).Msg("chop etish partiyasi")
				s.jobs.mu.Lock()
				job.Finished, job.Error, job.doneAt = true, "ichki xato", time.Now()
				s.jobs.mu.Unlock()
			}
		}()
		bctx := context.WithoutCancel(ctx)
		out := s.Print.PrintBatch(bctx, ps, func(done, total int) {
			s.jobs.mu.Lock()
			job.Done = done
			s.jobs.mu.Unlock()
		})
		s.jobs.mu.Lock()
		job.Done = len(out.Labels)
		job.Printed = out.Printed
		job.Labels = out.Labels
		job.Error = out.Error
		job.Finished = true
		job.doneAt = time.Now()
		s.jobs.mu.Unlock()
	}()
	c := s.jobs.snapshot(job)
	return &c, nil
}

// RecentLabels joriy smenada shu liniyada chop etilgan oxirgi 10 ta label (qayta chop etish uchun).
type RecentLabel struct {
	ID        int64     `json:"id"`
	Serial    string    `json:"serial"`
	Product   string    `json:"product"`
	PrintedAt time.Time `json:"printed_at"`
	Operator  string    `json:"operator"`
}

func (s *Service) RecentLabels(ctx context.Context, q queryer, lineID int64, sh *ShiftInfo) ([]RecentLabel, error) {
	out := []RecentLabel{}
	if sh == nil {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT l.id, l.serial, l.name_snapshot, l.printed_at, COALESCE(NULLIF(trim(u.first_name || ' ' || u.last_name), ''), u.login)
		FROM labels l JOIN users u ON u.id = l.operator_id
		WHERE l.line_id = $1 AND l.status = 'printed' AND l.printed_at >= $2 AND l.printed_at < $3
		ORDER BY l.printed_at DESC, l.id DESC LIMIT 10`, lineID, sh.Start, sh.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r RecentLabel
		if err := rows.Scan(&r.ID, &r.Serial, &r.Product, &r.PrintedAt, &r.Operator); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Reprint oxirgi 10 ta labeldan birini xuddi shu seriya bilan qayta chop etadi (hisob oshmaydi).
func (s *Service) Reprint(ctx context.Context, userID, lineID, labelID, bindingID int64, reason string) error {
	if oe := s.access(ctx, userID, lineID); oe != nil {
		return oe
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return badReq("Qayta chop etish sababini ko'rsating")
	}
	var shiftName string
	if err := s.withLine(ctx, lineID, func(tx pgx.Tx, st *Status) *OpError {
		if oe := requireOwner(st, userID); oe != nil {
			return oe
		}
		if st.State == StateStopped {
			return conflict("STOPPED", "Liniya to'xtagan: avval davom ettiring")
		}
		sh, err := s.CurrentShift(ctx, tx, s.now())
		if err != nil {
			return internalErr(err)
		}
		recent, err := s.RecentLabels(ctx, tx, lineID, sh)
		if err != nil {
			return internalErr(err)
		}
		found := false
		for _, r := range recent {
			if r.ID == labelID {
				found = true
			}
		}
		if !found {
			return badReq("Faqat joriy smenadagi oxirgi 10 ta labelni qayta chop etish mumkin")
		}
		var bl int64
		if err := tx.QueryRow(ctx, `SELECT line_id FROM line_printers WHERE id = $1`, bindingID).Scan(&bl); err != nil || bl != lineID {
			return badReq("Printer bog'lamasi noto'g'ri")
		}
		shiftName = sh.Name
		return nil
	}); err != nil {
		return err
	}
	name := s.operatorName(ctx, s.DB, userID)
	if err := s.Print.Reprint(ctx, labelID, userID, bindingID, reason, shiftName, name); err != nil {
		return opErr(502, "PRINT_FAILED", "Qayta chop etilmadi: "+err.Error())
	}
	return nil
}

// RecoverPending server qayta ishga tushganda yarim qolgan (pending) labellarni xato deb belgilaydi:
// ular chiqqan-chiqmaganini bilib bo'lmaydi, hisobga qo'shilmaydi (REJA.md 6.3). Har biri uchun print_events'ga ham yoziladi.
func (s *Service) RecoverPending(ctx context.Context) (int64, error) {
	tag, err := s.DB.Exec(ctx, `
		WITH rec AS (
			UPDATE labels SET status = 'failed', error = 'Server qayta ishga tushdi: natija noma''lum' WHERE status = 'pending' RETURNING id, line_id, printer_name
		)
		INSERT INTO print_events (line_id, label_id, printer_name, ok, stage, error, meta)
		SELECT line_id, id, printer_name, FALSE, 'recovery', 'Server qayta ishga tushdi: natija noma''lum', '{}'::jsonb FROM rec`)
	return tag.RowsAffected(), err
}
