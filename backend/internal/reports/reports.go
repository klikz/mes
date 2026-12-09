// Package reports hisobotlar (REJA.md 11): umumiy filtrlar, smena oynalari bo'yicha so'rovlar va XLSX eksport.
// Barcha vaqt hisoblari smena oynalariga bo'linadi (chegarada kesiladi), shuning uchun smena filtri har hisobotda bir xil ishlaydi.
package reports

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mes/internal/shift"
)

type Service struct {
	DB  *pgxpool.Pool
	Loc *time.Location
	Org string
}

// Filter umumiy filtrlar (REJA.md 11.1).
type Filter struct {
	From, To  time.Time // sanalar (mahalliy 00:00), ikkalasi ham kiradi
	Shift     int       // 0 = hammasi
	Lines     []int64
	Products  []int64
	Operator  int64
	Category  int64
	Reason    int64
	Kind      string // planned | unplanned
	Q         string // seriya bo'yicha qidiruv (labellar jurnali)
	Status    string // printed | failed | voided | pending
	Limit     int
	Offset    int
	Date      string // smena xulosasi: bitta sana
	DateShift int    // smena xulosasi: bitta smena
}

type Column struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"` // text | int | pct | dur | time | id
}

type Table struct {
	Title   string   `json:"title"`
	Columns []Column `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Totals  []any    `json:"totals,omitempty"`
}

type Report struct {
	Name      string    `json:"name"`
	Title     string    `json:"title"`
	Generated time.Time `json:"generated"`
	Period    string    `json:"period"`
	Table
	Tables []Table `json:"tables,omitempty"` // qo'shimcha jadvallar (alohida varaqlar)
	Total  int     `json:"total"`            // sahifalanadigan hisobotlar uchun umumiy qatorlar soni
	Note   string  `json:"note,omitempty"`
}

// Win bitta smena oynasi.
type Win struct {
	Start, End time.Time
	PlanDate   time.Time
	No         int
}

const maxDays = 93

// windows filtr oralig'idagi barcha (yoki tanlangan) smena oynalarini qaytaradi.
func (s *Service) windows(ctx context.Context, f Filter) ([]Win, error) {
	if f.To.Before(f.From) {
		return nil, fmt.Errorf("davr oxiri boshidan oldin bo'lishi mumkin emas")
	}
	if int(f.To.Sub(f.From).Hours()/24) >= maxDays {
		return nil, fmt.Errorf("davr %d kundan oshmasligi kerak", maxDays)
	}
	schedules, err := shift.Load(ctx, s.DB, s.Loc)
	if err != nil {
		return nil, err
	}
	var out []Win
	for d := f.From; !d.After(f.To); d = d.AddDate(0, 0, 1) {
		set, ok := shift.ScheduleFor(d, schedules, s.Loc)
		if !ok {
			continue
		}
		for _, sd := range set.Shifts {
			if f.Shift != 0 && sd.No != f.Shift {
				continue
			}
			st, en := sd.Window(d, s.Loc)
			out = append(out, Win{Start: st, End: en, PlanDate: d, No: sd.No})
		}
	}
	return out, nil
}

// qb so'rov argumentlari quruvchisi; $1..$4 — smena oynalari massivlari (win CTE), $5 — hozirgi vaqt.
type qb struct{ args []any }

const winCTE = `WITH win AS (SELECT ws, we, pd, sn FROM unnest($1::timestamptz[], $2::timestamptz[], $3::date[], $4::int[]) AS w(ws, we, pd, sn)), nowc AS (SELECT $5::timestamptz AS n)`

func newQB(wins []Win) *qb {
	ws := make([]time.Time, len(wins))
	we := make([]time.Time, len(wins))
	pd := make([]time.Time, len(wins))
	sn := make([]int32, len(wins))
	for i, w := range wins {
		ws[i], we[i], pd[i], sn[i] = w.Start, w.End, w.PlanDate, int32(w.No)
	}
	return &qb{args: []any{ws, we, pd, sn, time.Now()}} // $5 = hozirgi vaqt (ochiq davrlarni yopish uchun)
}

func (b *qb) add(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func (b *qb) idFilter(col string, ids []int64) string {
	if len(ids) == 0 {
		return ""
	}
	return " AND " + col + " = ANY(" + b.add(ids) + ")"
}

func (s *Service) period(f Filter) string {
	p := f.From.Format("02.01.2006")
	if !f.To.Equal(f.From) {
		p += " – " + f.To.Format("02.01.2006")
	}
	if f.Shift != 0 {
		p += fmt.Sprintf(", %d-smena", f.Shift)
	}
	return p
}

func newReport(name, title string, f Filter, s *Service, cols []Column) *Report {
	return &Report{Name: name, Title: title, Generated: time.Now().In(s.Loc), Period: s.period(f),
		Table: Table{Title: title, Columns: cols, Rows: [][]any{}}}
}

func pctOf(fact, plan int64) float64 {
	if plan <= 0 {
		return 0
	}
	return float64(fact) * 100 / float64(plan)
}

// Names mavjud hisobotlar.
var Names = []string{"production", "downtimes", "downtime-analysis", "shift-summary", "hourly", "operators", "labels", "handovers"}

// Run hisobotni bajaradi.
func (s *Service) Run(ctx context.Context, name string, f Filter) (*Report, error) {
	switch name {
	case "production":
		return s.production(ctx, f)
	case "downtimes":
		return s.downtimes(ctx, f)
	case "downtime-analysis":
		return s.downtimeAnalysis(ctx, f)
	case "shift-summary":
		return s.shiftSummary(ctx, f)
	case "hourly":
		return s.hourly(ctx, f)
	case "operators":
		return s.operators(ctx, f)
	case "labels":
		return s.labels(ctx, f)
	case "handovers":
		return s.handovers(ctx, f)
	}
	return nil, fmt.Errorf("noma'lum hisobot: %s", name)
}
