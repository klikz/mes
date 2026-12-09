package opflow

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"mes/internal/shift"
)

const dateLayout = "2006-01-02"

// ShiftInfo joriy smena (server vaqti bo'yicha).
type ShiftInfo struct {
	No       int       `json:"shift_no"`
	Name     string    `json:"name"`
	PlanDate string    `json:"plan_date"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	planDate time.Time
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CurrentShift at vaqtiga mos smena; ok=false bo'lsa hozir smena vaqti emas.
func (s *Service) CurrentShift(ctx context.Context, q queryer, at time.Time) (*ShiftInfo, error) {
	schedules, err := shift.Load(ctx, q, s.Loc)
	if err != nil {
		return nil, err
	}
	no, planDate, start, end, ok := shift.Current(at, schedules, s.Loc)
	if !ok {
		return nil, nil
	}
	name := fmt.Sprintf("%d-smena", no)
	if set, found := shift.ScheduleFor(planDate, schedules, s.Loc); found {
		for _, d := range set.Shifts {
			if d.No == no && d.Name != "" {
				name = d.Name
			}
		}
	}
	return &ShiftInfo{No: no, Name: name, PlanDate: planDate.Format(dateLayout), Start: start, End: end, planDate: planDate}, nil
}

// PlanItem reja qatori va uning faktini.
type PlanItem struct {
	ID          int64  `json:"plan_item_id"`
	LineID      int64  `json:"-"`
	Date        string `json:"plan_date"`
	ShiftNo     int    `json:"shift_no"`
	ProductID   int64  `json:"product_id"`
	Prefix      string `json:"prefix"`
	Name        string `json:"name"`
	Planned     int    `json:"planned"`
	Fact        int    `json:"fact"` // chop etilgan labellar
	Pending     int    `json:"-"`    // hozir chop etilayotganlar
	Remaining   int    `json:"remaining"`
	AllowOver   bool   `json:"allow_overplan"`
	Version     int    `json:"version"`
	ProductGone bool   `json:"-"`
}

const planItemSQL = `
	SELECT pi.id, pi.line_id, pi.plan_date, pi.shift_no, pi.product_id, p.prefix, p.name, pi.planned_qty, pi.allow_overplan, pi.version,
	       p.deleted_at IS NOT NULL,
	       (SELECT count(*) FROM labels l JOIN runs r ON r.id = l.run_id WHERE r.plan_item_id = pi.id AND l.status = 'printed'),
	       (SELECT count(*) FROM labels l JOIN runs r ON r.id = l.run_id WHERE r.plan_item_id = pi.id AND l.status = 'pending')
	FROM plan_items pi JOIN products p ON p.id = pi.product_id`

func scanPlanItem(row pgx.Row) (*PlanItem, error) {
	var it PlanItem
	var d time.Time
	if err := row.Scan(&it.ID, &it.LineID, &d, &it.ShiftNo, &it.ProductID, &it.Prefix, &it.Name, &it.Planned, &it.AllowOver, &it.Version,
		&it.ProductGone, &it.Fact, &it.Pending); err != nil {
		return nil, err
	}
	it.Date = d.Format(dateLayout)
	it.Remaining = it.Planned - it.Fact
	if it.Remaining < 0 {
		it.Remaining = 0
	}
	return &it, nil
}

// dayLocked kun tasdiqlanganmi (o'tgan kunlar avtomatik tasdiqlangan hisoblanadi).
func (s *Service) dayLocked(ctx context.Context, q queryer, lineID int64, date string) (bool, error) {
	var locked bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plan_days WHERE line_id = $1 AND plan_date = $2::date AND status = 'locked')`, lineID, date).Scan(&locked)
	return locked, err
}

// PlanForShift joriy smena reja qatorlari. status: ok | no_shift | not_locked.
func (s *Service) PlanForShift(ctx context.Context, q queryer, lineID int64, sh *ShiftInfo) ([]PlanItem, string, error) {
	if sh == nil {
		return []PlanItem{}, "no_shift", nil
	}
	locked, err := s.dayLocked(ctx, q, lineID, sh.PlanDate)
	if err != nil {
		return nil, "", err
	}
	if !locked {
		return []PlanItem{}, "not_locked", nil
	}
	rows, err := q.Query(ctx, planItemSQL+` WHERE pi.line_id = $1 AND pi.plan_date = $2::date AND pi.shift_no = $3 AND pi.planned_qty > 0 AND p.deleted_at IS NULL ORDER BY lower(p.prefix)`,
		lineID, sh.PlanDate, sh.No)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := []PlanItem{}
	for rows.Next() {
		it, err := scanPlanItem(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, *it)
	}
	return out, "ok", rows.Err()
}

// Kodlar: PLAN_CHANGED — reja o'zgargan (chop etishda run yopiladi); qolganlari oddiy rad etish.
const CodePlanChanged = "PLAN_CHANGED"

// checkPlanItem reja qatori hozir ishlab chiqarish uchun yaroqliligini tekshiradi (REJA.md 3B).
// expectVersion >= 0 bo'lsa, ilova ko'rgan versiya joriy versiya bilan solishtiriladi.
// changed=true bo'lsa xato "reja o'zgargan" turiga kiradi.
func (s *Service) checkPlanItem(ctx context.Context, q queryer, lineID, itemID int64, expectVersion int, at time.Time) (it *PlanItem, sh *ShiftInfo, oe *OpError, changed bool, err error) {
	it, err = scanPlanItem(q.QueryRow(ctx, planItemSQL+` WHERE pi.id = $1`, itemID))
	if err == pgx.ErrNoRows {
		return nil, nil, opErr(http.StatusConflict, CodePlanChanged, "Reja o'zgardi: bu model rejadan olib tashlangan"), true, nil
	}
	if err != nil {
		return nil, nil, nil, false, err
	}
	if it.LineID != lineID {
		return nil, nil, badReq("Reja qatori bu liniyaga tegishli emas"), false, nil
	}
	sh, err = s.CurrentShift(ctx, q, at)
	if err != nil {
		return nil, nil, nil, false, err
	}
	if sh == nil {
		return it, nil, opErr(http.StatusConflict, CodePlanChanged, "Hozir smena vaqti emas"), true, nil
	}
	if it.Date != sh.PlanDate || it.ShiftNo != sh.No || it.Planned <= 0 || it.ProductGone {
		return it, sh, opErr(http.StatusConflict, CodePlanChanged, "Reja o'zgardi: bu model joriy smena rejasida yo'q"), true, nil
	}
	locked, err := s.dayLocked(ctx, q, lineID, it.Date)
	if err != nil {
		return nil, nil, nil, false, err
	}
	if !locked {
		return it, sh, opErr(http.StatusConflict, CodePlanChanged, "Bugungi reja tasdiqlanmagan"), true, nil
	}
	if expectVersion >= 0 && expectVersion != it.Version {
		e := opErr(http.StatusConflict, CodePlanChanged, fmt.Sprintf("Reja o'zgardi: reja miqdori yangilandi (hozir %d)", it.Planned))
		e.Data = map[string]any{"planned": it.Planned, "version": it.Version}
		return it, sh, e, true, nil
	}
	return it, sh, nil, false, nil
}
