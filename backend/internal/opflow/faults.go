package opflow

import (
	"context"
	"time"
)

// Solution avval shu nosozlik uchun kiritilgan yechim (tavsiya sifatida ko'rsatiladi).
type Solution struct {
	Text   string    `json:"text"`
	Count  int       `json:"count"`
	LastAt time.Time `json:"last_at"`
}

// FaultInfo nosozlik turi va u bo'yicha oldin qanday yechim qo'llanganligi.
type FaultInfo struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Uses      int        `json:"uses"`
	LastUsed  *time.Time `json:"last_used"`
	Solutions []Solution `json:"solutions"`
}

// solutionsFor nosozlik bo'yicha oxirgi/eng ko'p qo'llangan yechimlar (bir xil matnlar birlashtiriladi).
func (s *Service) solutionsFor(ctx context.Context, q queryer, faultID int64, limit int) []Solution {
	rows, err := q.Query(ctx, `
		SELECT (array_agg(trim(resolution) ORDER BY ended_at DESC))[1], count(*), max(ended_at)
		FROM downtimes WHERE fault_id = $1 AND trim(resolution) <> '' AND ended_at IS NOT NULL
		GROUP BY lower(trim(resolution)) ORDER BY count(*) DESC, max(ended_at) DESC LIMIT $2`, faultID, limit)
	out := []Solution{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var x Solution
		if rows.Scan(&x.Text, &x.Count, &x.LastAt) == nil {
			out = append(out, x)
		}
	}
	return out
}

// Faults operator uchun nosozlik turlari ro'yxati: tanlangan sabab bilan eng ko'p ishlatilganlari birinchi,
// har biri uchun oldin qo'llangan yechimlar bilan (REJA: "oldin kiritilgan sabablar dropdown orqali tanlanadi").
func (s *Service) Faults(ctx context.Context, reasonID int64) ([]FaultInfo, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT f.id, f.name, count(d.id), max(d.started_at), count(d.id) FILTER (WHERE d.reason_id = $1) AS with_reason
		FROM fault_types f LEFT JOIN downtimes d ON d.fault_id = f.id
		WHERE f.is_active GROUP BY f.id, f.name ORDER BY with_reason DESC, count(d.id) DESC, lower(f.name) LIMIT 200`, reasonID)
	if err != nil {
		return nil, err
	}
	var out []FaultInfo
	for rows.Next() {
		var f FaultInfo
		var withReason int
		if err := rows.Scan(&f.ID, &f.Name, &f.Uses, &f.LastUsed, &withReason); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, f)
	}
	rows.Close()
	for i := range out {
		out[i].Solutions = s.solutionsFor(ctx, s.DB, out[i].ID, 5)
	}
	if out == nil {
		out = []FaultInfo{}
	}
	return out, nil
}
