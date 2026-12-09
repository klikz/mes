package opflow

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"mes/internal/config"
	"mes/internal/db"
	"mes/internal/printsvc"
)

// Integratsiya testlari lokal PostgreSQL'da ishlaydi; faqat o'zi yaratgan liniyalarga tegadi va yurak urishini tiklaydi.
func testEnv(t *testing.T) (*Service, context.Context, *time.Location) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Skip("sozlamalar yo'q: ", err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DSN())
	if err != nil {
		t.Skip("baza yo'q: ", err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation(cfg.TZ)
	ps := &printsvc.Service{DB: pool, Loc: loc, Log: zerolog.Nop()}
	svc := New(pool, loc, zerolog.Nop(), ps, 50)

	var hb *time.Time
	_ = pool.QueryRow(ctx, `SELECT at FROM system_heartbeat WHERE id = 1`).Scan(&hb)
	t.Cleanup(func() {
		if hb != nil {
			_, _ = pool.Exec(ctx, `INSERT INTO system_heartbeat (id, at) VALUES (1, $1) ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at`, *hb)
		} else {
			_, _ = pool.Exec(ctx, `DELETE FROM system_heartbeat`)
		}
	})
	return svc, ctx, loc
}

type fixture struct {
	line, user, user2, product, item int64
}

func newFixture(t *testing.T, svc *Service, ctx context.Context, tag string, planDate time.Time) *fixture {
	t.Helper()
	f := &fixture{}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db := svc.DB
	must(db.QueryRow(ctx, `INSERT INTO users (login, password_hash, first_name) VALUES ($1, 'x', 'Bir') RETURNING id`, "sa"+tag).Scan(&f.user))
	must(db.QueryRow(ctx, `INSERT INTO users (login, password_hash, first_name) VALUES ($1, 'x', 'Ikki') RETURNING id`, "sb"+tag).Scan(&f.user2))
	must(db.QueryRow(ctx, `INSERT INTO lines (code, name) VALUES ($1, 'Sched test') RETURNING id`, "SC-"+tag).Scan(&f.line))
	must(db.QueryRow(ctx, `INSERT INTO products (name, prefix) VALUES ($1, $2) RETURNING id`, "Sched "+tag, "SC"+strings.ToUpper(tag)).Scan(&f.product))
	must(db.QueryRow(ctx, `INSERT INTO plan_items (line_id, plan_date, shift_no, product_id, planned_qty) VALUES ($1, $2, 1, $3, 10) RETURNING id`, f.line, planDate, f.product).Scan(&f.item))
	for _, u := range []int64{f.user, f.user2} {
		_, err := db.Exec(ctx, `INSERT INTO user_lines (user_id, line_id) VALUES ($1, $2)`, u, f.line)
		must(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM downtimes WHERE line_id = $1`, `DELETE FROM line_state_events WHERE line_id = $1`, `DELETE FROM line_status WHERE line_id = $1`,
			`DELETE FROM handover_events WHERE handover_id IN (SELECT id FROM handovers WHERE line_id = $1)`, `DELETE FROM handovers WHERE line_id = $1`,
			`DELETE FROM runs WHERE line_id = $1`, `DELETE FROM plan_items WHERE line_id = $1`, `DELETE FROM line_sessions WHERE line_id = $1`,
			`DELETE FROM user_lines WHERE line_id = $1`, `DELETE FROM lines WHERE id = $1`,
		} {
			_, _ = db.Exec(ctx, q, f.line)
		}
		_, _ = db.Exec(ctx, `DELETE FROM products WHERE id = $1`, f.product)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, f.user, f.user2)
	})
	return f
}

// seedSession liniyada `started` vaqtidan beri ochiq seans (va ixtiyoriy run) yaratadi.
func seedSession(t *testing.T, svc *Service, ctx context.Context, f *fixture, started time.Time, withRun bool, runAt time.Time) {
	t.Helper()
	db := svc.DB
	var sid int64
	if err := db.QueryRow(ctx, `INSERT INTO line_sessions (line_id, operator_id, started_at) VALUES ($1, $2, $3) RETURNING id`, f.line, f.user, started).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	state := "waiting"
	var runID *int64
	since := started
	if withRun {
		var rid int64
		if err := db.QueryRow(ctx, `INSERT INTO runs (plan_item_id, line_id, session_id, started_at) VALUES ($1, $2, $3, $4) RETURNING id`, f.item, f.line, sid, runAt).Scan(&rid); err != nil {
			t.Fatal(err)
		}
		runID, state, since = &rid, "running", runAt
		if _, err := db.Exec(ctx, `INSERT INTO line_state_events (line_id, state, session_id, started_at, ended_at) VALUES ($1, 'waiting', $2, $3, $4)`, f.line, sid, started, runAt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO line_state_events (line_id, state, run_id, session_id, started_at) VALUES ($1, $2, $3, $4, $5)`, f.line, state, runID, sid, since); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO line_status (line_id, state, run_id, session_id, operator_id, changed_at) VALUES ($1, $2, $3, $4, $5, $6)`, f.line, state, runID, sid, f.user, since); err != nil {
		t.Fatal(err)
	}
}

func events(t *testing.T, svc *Service, ctx context.Context, line int64, loc *time.Location) []string {
	t.Helper()
	rows, err := svc.DB.Query(ctx, `SELECT state, started_at, ended_at FROM line_state_events WHERE line_id = $1 ORDER BY started_at, id`, line)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var st string
		var a time.Time
		var b *time.Time
		if err := rows.Scan(&st, &a, &b); err != nil {
			t.Fatal(err)
		}
		end := "..."
		if b != nil {
			end = b.In(loc).Format("15:04")
		}
		out = append(out, fmt.Sprintf("%s %s-%s", st, a.In(loc).Format("15:04"), end))
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("holat davrlari:\n got  %v\n want %v", got, want)
	}
}

// Smena standart jadvali: 1-smena 08:00–20:00, 2-smena 20:00–08:00.
func TestShiftEndTickAndAccept(t *testing.T) {
	svc, ctx, loc := testEnv(t)
	svc.Print = nil
	day := time.Date(2026, 3, 10, 0, 0, 0, 0, loc)
	f := newFixture(t, svc, ctx, "t1", day)
	svc.onlyLines = []int64{f.line}
	seedSession(t, svc, ctx, f, day.Add(10*time.Hour), true, day.Add(10*time.Hour+30*time.Minute))

	// smena tugamagan: hech narsa o'zgarmaydi
	if err := svc.Tick(ctx, day.Add(19*time.Hour+59*time.Minute)); err != nil {
		t.Fatal(err)
	}
	eq(t, events(t, svc, ctx, f.line, loc), []string{"waiting 10:00-10:30", "running 10:30-..."})

	// chegaradan keyin (retroaktiv: 20:00 vaqti bilan yopiladi)
	if err := svc.Tick(ctx, day.Add(20*time.Hour+5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	eq(t, events(t, svc, ctx, f.line, loc), []string{"waiting 10:00-10:30", "running 10:30-20:00", "shift_end 20:00-..."})
	var endReason, runReason, state string
	var sessEnd, runEnd time.Time
	if err := svc.DB.QueryRow(ctx, `SELECT end_reason, ended_at FROM line_sessions WHERE line_id = $1`, f.line).Scan(&endReason, &sessEnd); err != nil {
		t.Fatal(err)
	}
	if err := svc.DB.QueryRow(ctx, `SELECT end_reason, ended_at, result FROM runs WHERE line_id = $1`, f.line).Scan(&runReason, &runEnd, &state); err != nil {
		t.Fatal(err)
	}
	if endReason != "shift_end" || runReason != "shift_end" || state != "not_completed" || sessEnd.In(loc).Format("15:04") != "20:00" || runEnd.In(loc).Format("15:04") != "20:00" {
		t.Fatalf("seans=%s run=%s result=%s sess=%v run=%v", endReason, runReason, state, sessEnd, runEnd)
	}
	var n int
	_ = svc.DB.QueryRow(ctx, `SELECT count(*) FROM downtimes WHERE line_id = $1 AND source = 'system' AND ended_at IS NULL`, f.line).Scan(&n)
	if n != 1 {
		t.Fatalf("tizim to'xtalishi: %d", n)
	}
	// takror tick hech narsani o'zgartirmaydi
	if err := svc.Tick(ctx, day.Add(21*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(events(t, svc, ctx, f.line, loc)) != 3 {
		t.Fatal("takror tick yangi davr yaratdi")
	}

	// qabul qilish dialogi ma'lumoti va qabul qilish
	info, err := svc.PublicState(ctx, f.line)
	if err != nil || info["state"] != StateShiftEnd {
		t.Fatalf("public state: %v %v", info, err)
	}
	if ai := info["accept"].(*HandoverInfo); ai == nil || ai.Kind != "shift_end" || ai.FromOperatorID != f.user {
		t.Fatalf("accept info: %+v", info["accept"])
	}
	if err := svc.Accept(ctx, f.user2, f.line); err != nil {
		t.Fatal(err)
	}
	var st string
	var owner int64
	_ = svc.DB.QueryRow(ctx, `SELECT state, operator_id FROM line_status WHERE line_id = $1`, f.line).Scan(&st, &owner)
	if st != StateWaiting || owner != f.user2 {
		t.Fatalf("qabul qilingach: %s %d", st, owner)
	}
	_ = svc.DB.QueryRow(ctx, `SELECT count(*) FROM downtimes WHERE line_id = $1 AND ended_at IS NULL`, f.line).Scan(&n)
	if n != 0 {
		t.Fatalf("ochiq to'xtalish qoldi: %d", n)
	}
	if err := svc.Accept(ctx, f.user2, f.line); err == nil {
		t.Fatal("ikkinchi qabul rad etilishi kerak")
	}
}

func TestRecoverSystemDown(t *testing.T) {
	svc, ctx, loc := testEnv(t)
	day := time.Date(2026, 3, 11, 0, 0, 0, 0, loc)

	// 1) chegaradan oldin tiklanadi: tizim ishlamagan davri, holat davom etadi
	f := newFixture(t, svc, ctx, "r1", day)
	svc.onlyLines = []int64{f.line}
	seedSession(t, svc, ctx, f, day.Add(11*time.Hour), false, time.Time{})
	if _, err := svc.DB.Exec(ctx, `INSERT INTO system_heartbeat (id, at) VALUES (1, $1) ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at`, day.Add(12*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Recover(ctx, day.Add(15*time.Hour)); err != nil {
		t.Fatal(err)
	}
	eq(t, events(t, svc, ctx, f.line, loc), []string{"waiting 11:00-12:00", "system_down 12:00-15:00", "waiting 15:00-..."})

	// 2) o'chiq vaqtda smena chegarasi o'tgan: system_down chegaragacha, keyin "Smena tugadi"
	f2 := newFixture(t, svc, ctx, "r2", day)
	svc.onlyLines = []int64{f2.line}
	seedSession(t, svc, ctx, f2, day.Add(11*time.Hour), true, day.Add(11*time.Hour+30*time.Minute))
	if _, err := svc.DB.Exec(ctx, `INSERT INTO system_heartbeat (id, at) VALUES (1, $1) ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at`, day.Add(12*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Recover(ctx, day.Add(22*time.Hour)); err != nil {
		t.Fatal(err)
	}
	eq(t, events(t, svc, ctx, f2.line, loc), []string{"waiting 11:00-11:30", "running 11:30-12:00", "system_down 12:00-20:00", "shift_end 20:00-..."})
	var rr string
	_ = svc.DB.QueryRow(ctx, `SELECT end_reason FROM runs WHERE line_id = $1`, f2.line).Scan(&rr)
	if rr != "shift_end" {
		t.Fatalf("run yopilish sababi: %s", rr)
	}

	// 3) qisqa uzilish (< 60 s): oddiy tick, system_down yo'q
	f3 := newFixture(t, svc, ctx, "r3", day)
	svc.onlyLines = []int64{f3.line}
	seedSession(t, svc, ctx, f3, day.Add(11*time.Hour), false, time.Time{})
	if _, err := svc.DB.Exec(ctx, `INSERT INTO system_heartbeat (id, at) VALUES (1, $1) ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at`, day.Add(12*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Recover(ctx, day.Add(12*time.Hour+30*time.Second)); err != nil {
		t.Fatal(err)
	}
	eq(t, events(t, svc, ctx, f3.line, loc), []string{"waiting 11:00-..."})
}
