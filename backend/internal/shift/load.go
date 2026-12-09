package shift

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Queryer pool yoki tranzaksiya.
type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Load barcha smena jadvallarini kuchga kirish sanasi bo'yicha o'sish tartibida yuklaydi.
func Load(ctx context.Context, q Queryer, loc *time.Location) ([]Schedule, error) {
	rows, err := q.Query(ctx, `
		SELECT effective_from, shift_no, name, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI')
		FROM shift_schedules ORDER BY effective_from, shift_no`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		var ef time.Time
		var d Def
		if err := rows.Scan(&ef, &d.No, &d.Name, &d.Start, &d.End); err != nil {
			return nil, err
		}
		d.StartMin, _ = ParseClock(d.Start)
		d.EndMin, _ = ParseClock(d.End)
		ef = time.Date(ef.Year(), ef.Month(), ef.Day(), 0, 0, 0, 0, loc)
		if n := len(out); n > 0 && out[n-1].EffectiveFrom.Equal(ef) {
			out[n-1].Shifts = append(out[n-1].Shifts, d)
		} else {
			out = append(out, Schedule{EffectiveFrom: ef, Shifts: []Def{d}})
		}
	}
	return out, rows.Err()
}
