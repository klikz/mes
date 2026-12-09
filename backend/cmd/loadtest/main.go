// loadtest: ishlayotgan MES serveriga ko'p liniya/operator, jonli panel mijozlari va hisobot so'rovlari bilan
// yuklama beradi, so'ng bazaning yaxlitligini tekshiradi (REJA.md 16). Sinov ma'lumotlari oxirida o'chiriladi.
//
// Ishga tushirish:  go run ./cmd/loadtest -lines 20 -labels 30
// Printer sifatida "AC-FILE-*" fayl-printerlari ishlatiladi (haqiqiy printer kerak emas).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"mes/internal/config"
	"mes/internal/db"
)

var (
	baseURL  = flag.String("url", "http://localhost:8080", "server manzili")
	nLines   = flag.Int("lines", 20, "liniyalar (va operatorlar) soni")
	nLabels  = flag.Int("labels", 30, "har liniyada chop etiladigan labellar")
	batch    = flag.Int("batch", 5, "bir martalik chop etish miqdori")
	nWS      = flag.Int("ws", 20, "jonli panel (WebSocket) mijozlari")
	nAdmins  = flag.Int("admins", 3, "hisobot/panel so'rovlarini yuboradigan parallel foydalanuvchilar")
	withStop = flag.Bool("stops", true, "operatorlar vaqti-vaqti bilan to'xtatib/davom ettirsin")
	keep     = flag.Bool("keep", false, "sinov ma'lumotlarini o'chirmaslik")
	poll     = flag.Duration("poll", 2*time.Second, "operator telefoni holat so'rash oralig'i")
)

const pass = "123456" // sinov operatorlari paroli (faqat shu sinov uchun)

var httpc = &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{MaxIdleConns: 500, MaxIdleConnsPerHost: 500, IdleConnTimeout: 90 * time.Second}}

// ---------- o'lchovlar ----------

type metric struct {
	mu   sync.Mutex
	d    []time.Duration
	errs map[string]int
}

var metrics = map[string]*metric{}
var mmu sync.Mutex

func m(name string) *metric {
	mmu.Lock()
	defer mmu.Unlock()
	if metrics[name] == nil {
		metrics[name] = &metric{errs: map[string]int{}}
	}
	return metrics[name]
}

func (x *metric) ok(d time.Duration) {
	x.mu.Lock()
	x.d = append(x.d, d)
	x.mu.Unlock()
}
func (x *metric) fail(why string) {
	x.mu.Lock()
	x.errs[why]++
	x.mu.Unlock()
}

// ---------- HTTP ----------

type apiErr struct {
	status int
	code   string
	msg    string
}

func (e *apiErr) Error() string { return fmt.Sprintf("%d %s %s", e.status, e.code, e.msg) }

func call(method, path, token string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, *baseURL+"/api"+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := httpc.Do(req)
	if err != nil {
		return &apiErr{0, "NET", err.Error()}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.Unmarshal(raw, &e)
		return &apiErr{res.StatusCode, e.Code, e.Error}
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// timed so'rovni o'lchaydi va xatoni qayd etadi.
func timed(name, method, path, token string, body, out any) error {
	t := time.Now()
	err := call(method, path, token, body, out)
	if err != nil {
		m(name).fail(strings.Split(err.Error(), " ")[0] + " " + trunc(err.Error(), 60))
	} else {
		m(name).ok(time.Since(t))
	}
	return err
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func login(user, pw, client string) (string, error) {
	var r struct {
		Token string `json:"token"`
	}
	if err := timed("login", "POST", "/auth/login", "", map[string]any{"login": user, "password": pw, "client": client}, &r); err != nil {
		return "", err
	}
	return r.Token, nil
}

// ---------- tayyorlov ----------

type lineSetup struct {
	id      int64
	code    string
	user    string
	binding int64
	itemID  int64
}

func main() {
	flag.Parse()
	cfg, err := config.Load()
	must(err)
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DSN())
	must(err)
	defer pool.Close()

	admin, err := login(cfg.SuperadminLogin, cfg.SuperadminPassword, "web")
	must(err)
	cleanup(ctx, pool) // oldingi yarim qolgan sinovdan qolganlar
	if !*keep {
		defer cleanup(ctx, pool)
	}

	fmt.Printf("Tayyorlov: %d liniya, %d operator...\n", *nLines, *nLines)
	var shiftInfo struct {
		Current *struct {
			PlanDate string `json:"plan_date"`
			ShiftNo  int    `json:"shift_no"`
		} `json:"current"`
	}
	must(call("GET", "/shifts/current", admin, nil, &shiftInfo))
	if shiftInfo.Current == nil {
		must(fmt.Errorf("hozir smena vaqti emas"))
	}
	var prod struct {
		ID int64 `json:"id"`
	}
	must(call("POST", "/products", admin, map[string]any{"name": "Yuklama modeli", "prefix": "LT"}, &prod))
	var tpl struct {
		ID int64 `json:"id"`
	}
	must(call("POST", "/label-templates", admin, map[string]any{
		"name": "Yuklama shabloni", "width_mm": 50, "height_mm": 30, "dpi": 300, "density": 8, "speed": 4, "gap_mm": 2,
		"definition": map[string]any{"version": 1, "elements": []map[string]any{
			{"id": "a", "type": "text", "x": 2, "y": 2, "width": 40, "height": 6, "binding": "serial", "dataSource": "backend", "fontSize": 10},
			{"id": "b", "type": "barcode", "x": 2, "y": 10, "width": 40, "height": 10, "binding": "serial", "dataSource": "backend", "format": "code128"},
		}},
	}, &tpl))

	lines := make([]*lineSetup, *nLines)
	for i := range lines {
		code := fmt.Sprintf("LT-%03d", i+1)
		ls := &lineSetup{code: code, user: fmt.Sprintf("ltop%03d", i+1)}
		var l struct {
			ID int64 `json:"id"`
		}
		must(call("POST", "/lines", admin, map[string]any{"code": code, "name": "Yuklama " + code}, &l))
		ls.id = l.ID
		var b struct {
			ID int64 `json:"id"`
		}
		must(call("POST", "/printers", admin, map[string]any{"line_id": l.ID, "printer_name": fmt.Sprintf("AC-FILE-LT%03d", i+1), "label_template_id": tpl.ID, "print_language": "tspl"}, &b))
		ls.binding = b.ID
		must(call("POST", "/users", admin, map[string]any{"login": ls.user, "password": pass, "first_name": "Yuklama", "permissions": []map[string]any{{"key": "mobile", "level": "manage"}}, "line_ids": []int64{l.ID}}, nil))
		must(call("PUT", "/plans/cell", admin, map[string]any{"line_id": l.ID, "date": shiftInfo.Current.PlanDate, "shift_no": shiftInfo.Current.ShiftNo, "product_id": prod.ID, "planned_qty": *nLabels + 10}, nil))
		must(call("POST", "/plans/lock", admin, map[string]any{"line_id": l.ID, "from": shiftInfo.Current.PlanDate, "to": shiftInfo.Current.PlanDate, "action": "lock"}, nil))
		lines[i] = ls
	}

	var base struct {
		Pool struct {
			Waited int64 `json:"waited"`
		} `json:"pool"`
	}
	_ = base

	// ---------- yuklama ----------
	fmt.Printf("Yuklama: %d operator x %d label (%d tadan), %d WS mijoz, %d hisobot foydalanuvchisi\n", *nLines, *nLabels, *batch, *nWS, *nAdmins)
	stop := make(chan struct{})
	var bg sync.WaitGroup
	var wsMsgs, wsBytes, wsConn int64
	for i := 0; i < *nWS; i++ {
		bg.Add(1)
		go func() {
			defer bg.Done()
			wsClient(admin, stop, &wsMsgs, &wsBytes, &wsConn)
		}()
	}
	for i := 0; i < *nAdmins; i++ {
		bg.Add(1)
		go func(i int) {
			defer bg.Done()
			adminLoad(admin, stop, i, shiftInfo.Current.PlanDate, shiftInfo.Current.ShiftNo)
		}(i)
	}

	start := time.Now()
	var wg sync.WaitGroup
	var printed int64
	for _, ls := range lines {
		wg.Add(1)
		go func(ls *lineSetup) {
			defer wg.Done()
			operator(ls, &printed)
		}(ls)
	}
	wg.Wait()
	elapsed := time.Since(start)
	time.Sleep(1500 * time.Millisecond) // jonli panel oxirgi o'zgarishlarni olishi uchun
	close(stop)
	bg.Wait()

	// ---------- tekshiruv ----------
	problems := verify(ctx, pool, lines, admin)
	report(elapsed, printed, wsMsgs, wsBytes, wsConn)
	var sys struct {
		DB struct {
			Pool struct {
				Max    int32 `json:"max"`
				Waited int64 `json:"waited"`
			} `json:"pool"`
		} `json:"db"`
	}
	if err := call("GET", "/system/status", admin, nil, &sys); err == nil {
		fmt.Printf("DB pool: max %d, kutgan so'rovlar (pool to'lgan): %d\n", sys.DB.Pool.Max, sys.DB.Pool.Waited)
	}
	if len(problems) > 0 {
		fmt.Println("\nMUAMMOLAR:")
		for _, p := range problems {
			fmt.Println(" -", p)
		}
		os.Exit(1)
	}
	fmt.Println("\nBarcha yaxlitlik tekshiruvlari o'tdi.")
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "Xato:", err)
		os.Exit(2)
	}
}

// ---------- operator ----------

type state struct {
	Plan []struct {
		ID int64 `json:"plan_item_id"`
	} `json:"plan"`
	Run *struct {
		Item struct {
			Version int `json:"version"`
		} `json:"item"`
	} `json:"run"`
	State string `json:"state"`
}

func operator(ls *lineSetup, printed *int64) {
	tok, err := login(ls.user, pass, "mobile")
	if err != nil {
		return
	}
	// telefon kabi doimiy holat so'rab turadi
	stopPoll := make(chan struct{})
	var pw sync.WaitGroup
	pw.Add(1)
	go func() {
		defer pw.Done()
		t := time.NewTicker(*poll)
		defer t.Stop()
		for {
			select {
			case <-stopPoll:
				return
			case <-t.C:
				_ = timed("state", "GET", fmt.Sprintf("/operator/state?line_id=%d", ls.id), tok, nil, &state{})
			}
		}
	}()
	defer func() {
		close(stopPoll)
		pw.Wait()
		_ = timed("session_finish", "POST", "/operator/session/finish", tok, map[string]any{"line_id": ls.id}, nil)
	}()

	if timed("session_start", "POST", "/operator/session/start", tok, map[string]any{"line_id": ls.id}, nil) != nil {
		return
	}
	var st state
	if timed("state", "GET", fmt.Sprintf("/operator/state?line_id=%d", ls.id), tok, nil, &st) != nil || len(st.Plan) == 0 {
		m("setup").fail("reja ro'yxati bo'sh")
		return
	}
	if timed("run_start", "POST", "/operator/runs/start", tok, map[string]any{"line_id": ls.id, "plan_item_id": st.Plan[0].ID}, nil) != nil {
		return
	}
	var reasons []struct {
		ID int64 `json:"id"`
	}
	_ = call("GET", "/meta/downtime-reasons", tok, nil, &reasons)

	n := 0
	for {
		// hisobni serverdan olamiz (telefon ekrani kabi): server o'lgan paytda natijasi yo'qolgan partiyalar ham hisobga kiradi
		var cur struct {
			Run *struct {
				Item struct {
					Fact int `json:"fact"`
				} `json:"item"`
			} `json:"run"`
		}
		if err := call("GET", fmt.Sprintf("/operator/state?line_id=%d", ls.id), tok, nil, &cur); err != nil || cur.Run == nil {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		done := cur.Run.Item.Fact
		if done >= *nLabels {
			break
		}
		n++
		count := *batch
		if done+count > *nLabels {
			count = *nLabels - done
		}
		var job struct {
			JobID string `json:"job_id"`
		}
		t := time.Now()
		if err := timed("print_start", "POST", "/operator/print", tok, map[string]any{"line_id": ls.id, "binding_id": ls.binding, "copies": count}, &job); err != nil {
			// telefon kabi: liniya to'xtagan bo'lsa (masalan, "davom ettirish" server uzilishida yo'qolgan), davom ettiradi
			if ae, ok := err.(*apiErr); ok && ae.code == "NOT_RUNNING" {
				_ = timed("resume", "POST", "/operator/downtimes/resume", tok, map[string]any{"line_id": ls.id}, nil)
			}
			time.Sleep(300 * time.Millisecond)
			continue
		}
		var res struct {
			Finished bool   `json:"finished"`
			Printed  int    `json:"printed"`
			Error    string `json:"error"`
		}
		for {
			time.Sleep(80 * time.Millisecond)
			if err := call("GET", "/operator/print/jobs/"+job.JobID, tok, nil, &res); err != nil {
				m("print_poll").fail(trunc(err.Error(), 50))
				break
			}
			if res.Finished {
				break
			}
		}
		m("print_batch").ok(time.Since(t))
		if res.Error != "" {
			m("print_batch").fail(trunc(res.Error, 60))
		}
		atomic.AddInt64(printed, int64(res.Printed))
		if res.Printed == 0 && res.Error != "" {
			time.Sleep(300 * time.Millisecond)
		}
		if *withStop && n%4 == 0 && len(reasons) > 0 {
			if timed("stop", "POST", "/operator/downtimes/start", tok, map[string]any{"line_id": ls.id, "reason_id": reasons[0].ID}, nil) == nil {
				time.Sleep(150 * time.Millisecond)
				_ = timed("resume", "POST", "/operator/downtimes/resume", tok, map[string]any{"line_id": ls.id}, nil)
			}
		}
	}
}

// ---------- fon yuklamasi ----------

func wsClient(token string, stop <-chan struct{}, msgs, bytesN, conns *int64) {
	url := "ws" + strings.TrimPrefix(*baseURL, "http") + "/api/live?token=" + token
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		m("ws_connect").fail(trunc(err.Error(), 60))
		return
	}
	defer conn.Close()
	atomic.AddInt64(conns, 1)
	go func() { <-stop; _ = conn.Close() }()
	var last time.Time
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		atomic.AddInt64(msgs, 1)
		atomic.AddInt64(bytesN, int64(len(data)))
		if !last.IsZero() {
			m("ws_gap").ok(time.Since(last))
		}
		last = time.Now()
	}
}

func adminLoad(token string, stop <-chan struct{}, i int, date string, shift int) {
	paths := []string{
		"/dashboard",
		"/reports/production?from=" + date + "&to=" + date,
		"/reports/hourly?from=" + date + "&to=" + date,
		"/reports/downtimes?from=" + date + "&to=" + date,
		"/reports/labels?from=" + date + "&to=" + date + "&limit=100",
		fmt.Sprintf("/reports/shift-summary?date=%s&shift=%d", date, shift),
	}
	for k := i; ; k++ {
		select {
		case <-stop:
			return
		case <-time.After(400 * time.Millisecond):
		}
		p := paths[k%len(paths)]
		name := "admin_" + strings.SplitN(strings.TrimPrefix(strings.SplitN(p, "?", 2)[0], "/"), "/", 3)[0]
		if strings.Contains(p, "/reports/") {
			name = "report_" + strings.Split(strings.SplitN(p, "?", 2)[0], "/")[2]
		}
		_ = timed(name, "GET", p, token, nil, nil)
	}
}

// ---------- yaxlitlik tekshiruvi ----------

func verify(ctx context.Context, pool *pgxpool.Pool, lines []*lineSetup, admin string) []string {
	var problems []string
	ids := make([]int64, len(lines))
	for i, l := range lines {
		ids[i] = l.id
	}
	var printed, failed, pending, distinct int64
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'printed'), count(*) FILTER (WHERE status = 'failed'), count(*) FILTER (WHERE status = 'pending'), count(DISTINCT serial) FROM labels WHERE line_id = ANY($1)`, ids).Scan(&printed, &failed, &pending, &distinct)
	want := int64(*nLines * *nLabels)
	if printed != want {
		problems = append(problems, fmt.Sprintf("chop etilgan labellar %d, kutilgan %d", printed, want))
	}
	if pending != 0 {
		problems = append(problems, fmt.Sprintf("%d ta label 'pending' holatida qolgan", pending))
	}
	if distinct != printed+failed+pending {
		problems = append(problems, fmt.Sprintf("seriyalar takrorlangan: %d noyob / %d jami", distinct, printed+failed+pending))
	}
	var counter int64
	_ = pool.QueryRow(ctx, `SELECT COALESCE(sum(last_value), 0) FROM serial_counters WHERE prefix = 'LT' AND counter_date = current_date`).Scan(&counter)
	if counter != printed+failed+pending {
		problems = append(problems, fmt.Sprintf("seriya hisoblagichi %d, label yozuvlari %d", counter, printed+failed+pending))
	}
	var events int64
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM print_events WHERE line_id = ANY($1)`, ids).Scan(&events)
	if events != printed+failed {
		problems = append(problems, fmt.Sprintf("print_events %d, label natijalari %d", events, printed+failed))
	}
	var broken, open int64
	_ = pool.QueryRow(ctx, `
		SELECT count(*) FROM (SELECT ended_at, lead(started_at) OVER (PARTITION BY line_id ORDER BY started_at, id) AS nxt, lead(id) OVER (PARTITION BY line_id ORDER BY started_at, id) AS nid
		FROM line_state_events WHERE line_id = ANY($1)) t WHERE nid IS NOT NULL AND ended_at IS DISTINCT FROM nxt`, ids).Scan(&broken)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT line_id FROM line_state_events WHERE line_id = ANY($1) AND ended_at IS NULL GROUP BY line_id HAVING count(*) > 1) t`, ids).Scan(&open)
	if broken != 0 || open != 0 {
		problems = append(problems, fmt.Sprintf("holat davrlarida bo'shliq/kesishish: %d, bir nechta ochiq davr: %d", broken, open))
	}
	var sessOpen int64
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM line_sessions WHERE line_id = ANY($1) AND ended_at IS NULL`, ids).Scan(&sessOpen)
	if sessOpen != 0 {
		problems = append(problems, fmt.Sprintf("%d ta seans yopilmagan", sessOpen))
	}
	// hisobot va panel bazadagi son bilan mos kelishi
	var rep struct {
		Totals []any `json:"totals"`
	}
	var shift struct {
		Current struct {
			PlanDate string `json:"plan_date"`
		} `json:"current"`
	}
	_ = call("GET", "/shifts/current", admin, nil, &shift)
	idStr := make([]string, len(ids))
	for i, id := range ids {
		idStr[i] = fmt.Sprint(id)
	}
	if err := call("GET", "/reports/production?from="+shift.Current.PlanDate+"&to="+shift.Current.PlanDate+"&lines="+strings.Join(idStr, ","), admin, nil, &rep); err == nil && len(rep.Totals) > 3 {
		if f, ok := rep.Totals[3].(float64); !ok || int64(f) != printed {
			problems = append(problems, fmt.Sprintf("ishlab chiqarish hisoboti jami %v, bazada %d", rep.Totals[3], printed))
		}
	}
	return problems
}

func cleanup(ctx context.Context, pool *pgxpool.Pool) {
	q := []string{
		`DELETE FROM print_events WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM labels WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM label_reprints WHERE label_id NOT IN (SELECT id FROM labels)`,
		`DELETE FROM downtimes WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM line_state_events WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM line_status WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM handover_events WHERE handover_id IN (SELECT id FROM handovers WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%'))`,
		`DELETE FROM handovers WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM runs WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM line_sessions WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM plan_items WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM plan_days WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM line_printers WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM user_lines WHERE line_id IN (SELECT id FROM lines WHERE code LIKE 'LT-%')`,
		`DELETE FROM lines WHERE code LIKE 'LT-%'`,
		`DELETE FROM idempotency_keys WHERE user_id IN (SELECT id FROM users WHERE login LIKE 'ltop%')`,
		`DELETE FROM audit_log WHERE user_id IN (SELECT id FROM users WHERE login LIKE 'ltop%')`,
		`DELETE FROM user_permissions WHERE user_id IN (SELECT id FROM users WHERE login LIKE 'ltop%')`,
		`DELETE FROM users WHERE login LIKE 'ltop%'`,
		`DELETE FROM serial_counters WHERE prefix = 'LT'`,
		`DELETE FROM label_template_versions WHERE template_id IN (SELECT id FROM label_templates WHERE name = 'Yuklama shabloni')`,
		`DELETE FROM label_templates WHERE name = 'Yuklama shabloni'`,
		`DELETE FROM products WHERE prefix = 'LT' OR prefix LIKE 'LT-%'`,
	}
	for _, s := range q {
		_, _ = pool.Exec(ctx, s)
	}
}

// ---------- hisobot ----------

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	i := int(float64(len(d)-1) * p)
	return d[i]
}

func report(elapsed time.Duration, printed, wsMsgs, wsBytes, wsConn int64) {
	fmt.Printf("\n=== NATIJA (%.1f s) ===\n", elapsed.Seconds())
	fmt.Printf("Chop etilgan labellar: %d  (%.1f label/s)\n", printed, float64(printed)/elapsed.Seconds())
	fmt.Printf("WebSocket: %d mijoz ulandi, %d xabar (%.1f KB)\n\n", wsConn, wsMsgs, float64(wsBytes)/1024)
	names := make([]string, 0, len(metrics))
	for n := range metrics {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("%-18s %7s %6s %9s %9s %9s %9s\n", "so'rov", "soni", "xato", "p50", "p95", "p99", "maks")
	for _, n := range names {
		x := metrics[n]
		sort.Slice(x.d, func(i, j int) bool { return x.d[i] < x.d[j] })
		errCount := 0
		for _, c := range x.errs {
			errCount += c
		}
		fmt.Printf("%-18s %7d %6d %9s %9s %9s %9s\n", n, len(x.d), errCount, rnd(pct(x.d, .5)), rnd(pct(x.d, .95)), rnd(pct(x.d, .99)), rnd(pct(x.d, 1)))
		for why, c := range x.errs {
			fmt.Printf("    xato x%d: %s\n", c, why)
		}
	}
}

func rnd(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return fmt.Sprintf("%dms", d.Milliseconds())
}
