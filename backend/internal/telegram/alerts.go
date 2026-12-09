package telegram

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// TypeSystem tizim ogohlantirishlari (disk, zaxira, printer xatolari...) — 6-hisobot turi.
const TypeSystem = "system"

// Alert hozir amal qilayotgan ogohlantirish. Key barqaror bo'lishi kerak (masalan "disk:D:\\").
type Alert struct {
	Key      string
	Severity string // warning | critical
	Text     string
}

const (
	alertCheckEvery = time.Minute
	alertConfirm    = 2 // ogohlantirish yoki tiklanish shuncha ketma-ket tekshiruvda ko'ringandan keyin xabar beriladi (titrashdan himoya)
	alertRemind     = 24 * time.Hour
)

type alertSeen struct{ present, absent int }

// CheckAlerts ogohlantirishlarni tekshiradi va holat o'zgarganda xabar beradi:
//   - yangi ogohlantirish: "⚠️ ..." (2 ketma-ket tekshiruvda tasdiqlangach)
//   - davom etayotgan: har 24 soatda eslatma
//   - bartaraf bo'lgan: "✅ Tiklandi: ..." (2 ketma-ket tekshiruvda ko'rinmagach)
func (s *Service) CheckAlerts(ctx context.Context, now time.Time) {
	if s.Alerts == nil {
		return
	}
	subs, err := s.subscribers(ctx)
	if err != nil || len(subs[TypeSystem]) == 0 {
		return
	}
	current := map[string]Alert{}
	for _, a := range s.Alerts(ctx) {
		current[a.Key] = a
	}

	s.mu.Lock()
	if s.alertState == nil {
		s.alertState = map[string]*alertSeen{}
	}
	for k := range current {
		st := s.alertState[k]
		if st == nil {
			st = &alertSeen{}
			s.alertState[k] = st
		}
		st.present++
		st.absent = 0
	}
	for k, st := range s.alertState {
		if _, ok := current[k]; !ok {
			st.absent++
			st.present = 0
		}
	}
	confirmed := map[string]bool{}
	cleared := map[string]bool{}
	for k, st := range s.alertState {
		if st.present >= alertConfirm {
			confirmed[k] = true
		}
		if st.absent >= alertConfirm {
			cleared[k] = true
			delete(s.alertState, k)
		}
	}
	s.mu.Unlock()

	for k := range confirmed {
		a := current[k]
		var notified *time.Time
		var resolved *time.Time
		err := s.DB.QueryRow(ctx, `SELECT last_notified_at, resolved_at FROM system_alerts WHERE key = $1`, k).Scan(&notified, &resolved)
		isNew := err == pgx.ErrNoRows || (err == nil && resolved != nil)
		if err != nil && err != pgx.ErrNoRows {
			continue
		}
		switch {
		case isNew:
			if _, err := s.DB.Exec(ctx, `
				INSERT INTO system_alerts (key, severity, message, first_seen, last_notified_at, resolved_at) VALUES ($1, $2, $3, $4, $4, NULL)
				ON CONFLICT (key) DO UPDATE SET severity = EXCLUDED.severity, message = EXCLUDED.message, first_seen = EXCLUDED.first_seen,
					last_notified_at = EXCLUDED.last_notified_at, resolved_at = NULL, occurrences = system_alerts.occurrences + 1`,
				k, a.Severity, a.Text, now); err != nil {
				continue
			}
			s.broadcastAlert(ctx, subs, fmt.Sprintf("alert-%s-%d", k, now.Unix()), now, alertTitle(a.Severity)+" "+a.Text+"\n"+s.fmtT(now))
		case notified != nil && now.Sub(*notified) >= alertRemind:
			_, _ = s.DB.Exec(ctx, `UPDATE system_alerts SET last_notified_at = $2, message = $3 WHERE key = $1`, k, now, a.Text)
			s.broadcastAlert(ctx, subs, fmt.Sprintf("alert-%s-r%d", k, now.Unix()), now, "🔁 Hali bartaraf etilmagan: "+a.Text+"\n"+s.fmtT(now))
		default:
			_, _ = s.DB.Exec(ctx, `UPDATE system_alerts SET message = $2 WHERE key = $1`, k, a.Text)
		}
	}
	for k := range cleared {
		var msg string
		err := s.DB.QueryRow(ctx, `UPDATE system_alerts SET resolved_at = $2 WHERE key = $1 AND resolved_at IS NULL RETURNING message`, k, now).Scan(&msg)
		if err != nil {
			continue
		}
		s.broadcastAlert(ctx, subs, fmt.Sprintf("alert-%s-ok%d", k, now.Unix()), now, "✅ Tiklandi: "+msg+"\n"+s.fmtT(now))
	}
}

func alertTitle(sev string) string {
	if sev == "critical" {
		return "🚨 Jiddiy ogohlantirish:"
	}
	return "⚠️ Ogohlantirish:"
}

func (s *Service) broadcastAlert(ctx context.Context, subs map[string][]chatRef, key string, at time.Time, text string) {
	for _, c := range subs[TypeSystem] {
		if at.Before(c.since) {
			continue
		}
		if err := s.Enqueue(ctx, c.id, TypeSystem, key, text); err != nil {
			s.Log.Error().Err(err).Msg("telegram: ogohlantirishni navbatga yozib bo'lmadi")
		}
	}
}
