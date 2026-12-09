package printsvc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"mes/internal/config"
	"mes/internal/db"
)

// Integratsiya testi: lokal PostgreSQL va fayl-printer (AC-FILE-TSPL) kerak; ma'lumot oxirida tozalanadi.
func TestPrintBatchIntegration(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Skip("sozlamalar yo'q: ", err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DSN())
	if err != nil {
		t.Skip("baza yo'q: ", err)
	}
	defer pool.Close()
	loc, _ := time.LoadLocation(cfg.TZ)
	svc := &Service{DB: pool, Loc: loc, Log: zerolog.Nop()}

	var userID, lineID, prodID, tplID, bindID, sessID, itemID, runID int64
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `INSERT INTO users (login, password_hash, first_name) VALUES ('ptest', 'x', 'Test') RETURNING id`).Scan(&userID))
	must(pool.QueryRow(ctx, `INSERT INTO lines (code, name) VALUES ('PT-1', 'Test liniya') RETURNING id`).Scan(&lineID))
	must(pool.QueryRow(ctx, `INSERT INTO products (name, prefix) VALUES ('Test model', 'ZZT') RETURNING id`).Scan(&prodID))
	def, _ := json.Marshal(map[string]any{"version": 1, "elements": []any{
		map[string]any{"id": "a", "type": "text", "x": 2, "y": 2, "width": 40, "height": 6, "binding": "serial", "dataSource": "backend", "fontSize": 10},
	}})
	must(pool.QueryRow(ctx, `INSERT INTO label_templates (name, width_mm, height_mm, definition) VALUES ('T', 50, 30, $1::jsonb) RETURNING id`, string(def)).Scan(&tplID))
	must(pool.QueryRow(ctx, `INSERT INTO line_printers (line_id, windows_printer_name, label_template_id, print_language) VALUES ($1, 'AC-FILE-TSPL', $2, 'tspl') RETURNING id`, lineID, tplID).Scan(&bindID))
	must(pool.QueryRow(ctx, `INSERT INTO line_sessions (line_id, operator_id) VALUES ($1, $2) RETURNING id`, lineID, userID).Scan(&sessID))
	must(pool.QueryRow(ctx, `INSERT INTO plan_items (line_id, plan_date, shift_no, product_id, planned_qty) VALUES ($1, current_date, 1, $2, 10) RETURNING id`, lineID, prodID).Scan(&itemID))
	must(pool.QueryRow(ctx, `INSERT INTO runs (plan_item_id, line_id, session_id) VALUES ($1, $2, $3) RETURNING id`, itemID, lineID, sessID).Scan(&runID))
	defer func() {
		for _, q := range []string{
			`DELETE FROM print_events WHERE line_id = $1`,
			`DELETE FROM label_reprints WHERE label_id IN (SELECT id FROM labels WHERE line_id = $1)`,
			`DELETE FROM labels WHERE line_id = $1`,
			`DELETE FROM runs WHERE line_id = $1`,
			`DELETE FROM plan_items WHERE line_id = $1`,
			`DELETE FROM line_sessions WHERE line_id = $1`,
			`DELETE FROM line_printers WHERE line_id = $1`,
		} {
			_, _ = pool.Exec(ctx, q, lineID)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM serial_counters WHERE prefix = 'ZZT'`)
		_, _ = pool.Exec(ctx, `DELETE FROM label_templates WHERE id = $1`, tplID)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, prodID)
		_, _ = pool.Exec(ctx, `DELETE FROM lines WHERE id = $1`, lineID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	}()

	req := Request{RunID: runID, LineID: lineID, ProductID: prodID, OperatorID: userID, BindingID: bindID, Copies: 3, ShiftName: "1-smena", OperatorName: "Test"}
	var steps []int
	out := svc.PrintBatch(ctx, req, func(done, total int) { steps = append(steps, done) })
	if out.Printed != 3 || out.Error != "" || len(out.Labels) != 3 {
		t.Fatalf("natija: %+v", out)
	}
	if len(steps) != 3 || steps[2] != 3 {
		t.Fatalf("progress: %v", steps)
	}
	seen := map[string]bool{}
	for _, l := range out.Labels {
		if seen[l.Serial] || len(l.Serial) != len("ZZT")+3+5+1 {
			t.Fatalf("seriya: %q", l.Serial)
		}
		seen[l.Serial] = true
	}
	var printed, counter int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM labels WHERE run_id = $1 AND status = 'printed' AND printed_at IS NOT NULL`, runID).Scan(&printed))
	must(pool.QueryRow(ctx, `SELECT last_value FROM serial_counters WHERE prefix = 'ZZT'`).Scan(&counter))
	if printed != 3 || counter != 3 {
		t.Fatalf("printed=%d counter=%d", printed, counter)
	}
	var events int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM print_events WHERE line_id = $1 AND ok`, lineID).Scan(&events))
	if events != 3 {
		t.Fatalf("print_events=%d", events)
	}

	// qayta chop etish: yangi seriya olinmaydi, hisob oshmaydi
	must(svc.Reprint(ctx, out.Labels[0].ID, userID, bindID, "xira chiqdi", "1-smena", "Test"))
	var reprints, total int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM label_reprints WHERE label_id = $1`, out.Labels[0].ID).Scan(&reprints))
	must(pool.QueryRow(ctx, `SELECT count(*) FROM labels WHERE run_id = $1`, runID).Scan(&total))
	if reprints != 1 || total != 3 {
		t.Fatalf("reprints=%d total=%d", reprints, total)
	}

	// printer xatosi: birinchi xatoda to'xtaydi, label failed, hisob oshmaydi
	_, err = pool.Exec(ctx, `UPDATE line_printers SET windows_printer_name = 'Mavjud Emas Printer' WHERE id = $1`, bindID)
	must(err)
	out = svc.PrintBatch(ctx, req, nil)
	if out.Printed != 0 || out.Error == "" || len(out.Labels) != 1 || out.Labels[0].Status != "failed" {
		t.Fatalf("xato natijasi: %+v", out)
	}
	var failed int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM labels WHERE run_id = $1 AND status = 'failed' AND error <> ''`, runID).Scan(&failed))
	if failed != 1 {
		t.Fatalf("failed=%d", failed)
	}
	// failed seriya qayta ishlatilmaydi
	must(pool.QueryRow(ctx, `SELECT last_value FROM serial_counters WHERE prefix = 'ZZT'`).Scan(&counter))
	if counter != 4 {
		t.Fatalf("hisoblagich failed dan keyin = %d, kutilgani 4", counter)
	}
}
