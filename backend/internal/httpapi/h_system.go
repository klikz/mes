package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"

	"mes/internal/telegram"
)

// health tashqi nazorat uchun: baza javob bermasa 503 qaytaradi.
func (s *Server) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	t := time.Now()
	dbOK := s.DB.Ping(ctx) == nil
	code := http.StatusOK
	if !dbOK {
		code = http.StatusServiceUnavailable
	}
	c.JSON(code, gin.H{"ok": dbOK, "db": dbOK, "db_ms": time.Since(t).Milliseconds(), "time": time.Now().In(s.Loc)})
}

func (s *Server) superOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		if u := cur(c); u == nil || !u.IsSuper {
			fail(c, http.StatusForbidden, "Faqat superadmin uchun")
			return
		}
		c.Next()
	}
}

type diskInfo struct {
	Path      string  `json:"path"`
	FreeGB    float64 `json:"free_gb"`
	TotalGB   float64 `json:"total_gb"`
	FreePct   float64 `json:"free_pct"`
	Available bool    `json:"available"`
}

func diskOf(path string) diskInfo {
	free, total, ok := diskFree(path)
	d := diskInfo{Path: path, Available: ok}
	if ok && total > 0 {
		d.FreeGB = float64(free) / (1 << 30)
		d.TotalGB = float64(total) / (1 << 30)
		d.FreePct = float64(free) * 100 / float64(total)
	}
	return d
}

// systemStatus monitoring: server, baza, disk, zaxira, printer/telegram navbatlari (REJA.md 14.3).
func (s *Server) systemStatus(c *gin.Context) {
	ctx := c.Request.Context()
	var dbVersion string
	var dbSize int64
	t := time.Now()
	_ = s.DB.QueryRow(ctx, `SELECT current_setting('server_version'), pg_database_size(current_database())`).Scan(&dbVersion, &dbSize)
	dbMs := time.Since(t).Milliseconds()
	stat := s.DB.Stat()

	count := func(q string) int64 {
		var n int64
		_ = s.DB.QueryRow(ctx, q).Scan(&n)
		return n
	}
	warnings := []string{}
	disks := []diskInfo{diskOf(".")}
	if s.Backup != nil {
		bs := s.Backup.Status()
		if bs.Dir != "" {
			disks = append(disks, diskOf(bs.Dir))
		}
		if bs.CopyDir != "" {
			disks = append(disks, diskOf(bs.CopyDir))
		}
		warnings = append(warnings, bs.Warnings...)
	}
	for _, a := range s.alerts(ctx) {
		warnings = append(warnings, a.Text)
	}
	if !s.Tg.Status().TokenSet {
		warnings = append(warnings, "Telegram bot tokeni belgilanmagan")
	}

	out := gin.H{
		"version": s.Version, "started": s.Started, "uptime_seconds": int64(time.Since(s.Started).Seconds()),
		"server_time": time.Now().In(s.Loc), "timezone": s.Cfg.TZ, "go": runtime.Version(), "os": runtime.GOOS + "/" + runtime.GOARCH,
		"db": gin.H{"version": dbVersion, "size_mb": float64(dbSize) / (1 << 20), "ping_ms": dbMs,
			"pool": gin.H{"max": stat.MaxConns(), "in_use": stat.AcquiredConns(), "idle": stat.IdleConns(), "waited": stat.EmptyAcquireCount()}},
		"disks":    disks,
		"live":     gin.H{"ws_clients": s.Hub.Clients()},
		"print":    gin.H{"pending": count(`SELECT count(*) FROM labels WHERE status = 'pending'`), "failed_last_hour": count(`SELECT count(*) FROM labels WHERE status = 'failed' AND created_at > now() - interval '1 hour'`)},
		"lines":    gin.H{"active": count(`SELECT count(*) FROM lines WHERE is_active AND NOT is_archived`), "with_operator": count(`SELECT count(*) FROM line_status WHERE session_id IS NOT NULL`)},
		"telegram": gin.H{"bot": s.Tg.Status(), "queued": count(`SELECT count(*) FROM telegram_outbox WHERE status = 'queued'`)},
		"warnings": warnings,
	}
	if s.Backup != nil {
		out["backup"] = s.Backup.Status()
	}
	c.JSON(http.StatusOK, out)
}

// systemBackup zaxira nusxani hozir oladi (fonda; natija holatda ko'rinadi).
func (s *Server) systemBackup(c *gin.Context) {
	if s.Backup == nil {
		fail(c, http.StatusServiceUnavailable, "Zaxira xizmati sozlanmagan")
		return
	}
	if s.Backup.Status().Running {
		fail(c, http.StatusConflict, "Zaxira nusxa olish allaqachon ketmoqda")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "system.backup", "system", "", nil, nil)
	go func() {
		if res, err := s.Backup.Backup(context.Background()); err != nil {
			s.Log.Error().Err(err).Msg("zaxira nusxa (qo'lda) olinmadi")
		} else {
			s.Log.Info().Str("fayl", res.File).Msg("zaxira nusxa (qo'lda) olindi")
		}
	}()
	c.JSON(http.StatusAccepted, gin.H{"ok": true})
}

// alerts hozir amal qilayotgan tizim ogohlantirishlari. Telegram'ga holat o'zgarganda yuboriladi (telegram.CheckAlerts)
// va "Tizim holati" sahifasida ko'rsatiladi.
func (s *Server) alerts(ctx context.Context) []telegram.Alert {
	var out []telegram.Alert
	add := func(key, sev, text string) { out = append(out, telegram.Alert{Key: key, Severity: sev, Text: text}) }

	// disk
	paths := []string{"."}
	if s.Backup != nil {
		st := s.Backup.Status()
		if st.Dir != "" {
			paths = append(paths, st.Dir)
		}
		if st.CopyDir != "" {
			paths = append(paths, st.CopyDir)
		}
	}
	seen := map[string]bool{}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		d := diskOf(abs)
		if !d.Available {
			continue
		}
		switch {
		case d.FreePct < 5:
			add("disk:"+abs, "critical", fmt.Sprintf("Diskda bo'sh joy juda kam: %s — %.1f GB (%.0f%%)", abs, d.FreeGB, d.FreePct))
		case d.FreePct < 10:
			add("disk:"+abs, "warning", fmt.Sprintf("Diskda bo'sh joy kam: %s — %.1f GB (%.0f%%)", abs, d.FreeGB, d.FreePct))
		}
	}

	// zaxira nusxa
	if s.Backup != nil {
		bs := s.Backup.Status()
		interval := time.Duration(bs.Interval) * time.Hour
		uptime := time.Since(s.Started)
		switch {
		case len(bs.Files) == 0 && uptime > 10*time.Minute:
			add("backup:none", "critical", "Zaxira nusxa hali birorta ham olinmagan")
		case len(bs.Files) > 0 && time.Since(bs.Files[0].ModTime) > 2*interval && uptime > interval/2:
			add("backup:stale", "critical", fmt.Sprintf("Oxirgi zaxira nusxa %d soat oldin olingan (har %d soatda kutiladi)", int(time.Since(bs.Files[0].ModTime).Hours()), bs.Interval))
		}
		if bs.Last != nil && bs.Last.Error != "" {
			add("backup:error", "critical", "Zaxira nusxa olinmadi: "+trunc(bs.Last.Error, 200))
		}
	}

	// printer xatolari: oxirgi 15 daqiqada 3 va undan ko'p
	rows, err := s.DB.Query(ctx, `
		SELECT printer_name, count(*), (array_agg(error ORDER BY created_at DESC))[1]
		FROM print_events WHERE NOT ok AND stage <> 'recovery' AND created_at > now() - interval '15 minutes'
		GROUP BY printer_name HAVING count(*) >= 3 ORDER BY 2 DESC`)
	if err == nil {
		for rows.Next() {
			var name, last string
			var n int
			if rows.Scan(&name, &n, &last) == nil {
				add("printer:"+name, "warning", fmt.Sprintf("Printer %q: 15 daqiqada %d ta chop etish xatosi. Oxirgisi: %s", name, n, trunc(last, 160)))
			}
		}
		rows.Close()
	}

	// qotib qolgan labellar
	var stuck int64
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM labels WHERE status = 'pending' AND created_at < now() - interval '3 minutes'`).Scan(&stuck)
	if stuck > 0 {
		add("print:stuck", "warning", fmt.Sprintf("%d ta label uzoq vaqt 'chop etilmoqda' holatida qolgan", stuck))
	}
	return out
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
