package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"mes/internal/config"
	"mes/internal/db"
	"mes/internal/reports"
)

// fakeTG soxta Telegram Bot API serveri.
type fakeTG struct {
	mu       sync.Mutex
	srv      *httptest.Server
	updates  []Update
	offsets  []int64
	sent     []sentMsg
	failWith func(chatID int64) (code int, desc string, retry int) // nil = muvaffaqiyatli
}

type sentMsg struct {
	chat int64
	text string
}

func newFake() *fakeTG {
	f := &fakeTG{}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	return f
}

func (f *fakeTG) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var p map[string]any
	_ = json.Unmarshal(body, &p)
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	w.Header().Set("Content-Type", "application/json")
	f.mu.Lock()
	defer f.mu.Unlock()
	switch method {
	case "getMe":
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"first_name":"MES","username":"mes_test_bot"}}`))
	case "getUpdates":
		off, _ := p["offset"].(float64)
		f.offsets = append(f.offsets, int64(off))
		var out []Update
		for _, u := range f.updates {
			if u.UpdateID >= int64(off) {
				out = append(out, u)
			}
		}
		b, _ := json.Marshal(map[string]any{"ok": true, "result": out})
		_, _ = w.Write(b)
	case "sendMessage":
		chat := int64(p["chat_id"].(float64))
		if f.failWith != nil {
			if code, desc, retry := f.failWith(chat); code != 0 {
				w.WriteHeader(code)
				b, _ := json.Marshal(map[string]any{"ok": false, "error_code": code, "description": desc, "parameters": map[string]any{"retry_after": retry}})
				_, _ = w.Write(b)
				return
			}
		}
		f.sent = append(f.sent, sentMsg{chat, p["text"].(string)})
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}
}

func (f *fakeTG) sentTo(chat int64) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, m := range f.sent {
		if m.chat == chat {
			out = append(out, m.text)
		}
	}
	return out
}

type env struct {
	svc *Service
	ctx context.Context
	loc *time.Location
	fk  *fakeTG
}

func setup(t *testing.T) *env {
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
	fk := newFake()
	t.Cleanup(fk.srv.Close)
	rep := &reports.Service{DB: pool, Loc: loc, Org: "Test"}
	svc := New(pool, loc, zerolog.Nop(), rep, "TESTTOKEN", fk.srv.URL)
	// test chatlarini tozalash (chat_id -9000000 dan kichik)
	clean := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM telegram_outbox WHERE chat_id IN (SELECT id FROM telegram_chats WHERE chat_id <= -9000000 OR chat_id = 900001)`)
		_, _ = pool.Exec(ctx, `DELETE FROM telegram_chat_types WHERE chat_id IN (SELECT id FROM telegram_chats WHERE chat_id <= -9000000 OR chat_id = 900001)`)
		_, _ = pool.Exec(ctx, `DELETE FROM telegram_chats WHERE chat_id <= -9000000 OR chat_id = 900001`)
	}
	clean()
	t.Cleanup(clean)
	return &env{svc: svc, ctx: ctx, loc: loc, fk: fk}
}

func (e *env) chatStatus(t *testing.T, tgID int64) string {
	t.Helper()
	var st string
	if err := e.svc.DB.QueryRow(e.ctx, `SELECT status FROM telegram_chats WHERE chat_id = $1`, tgID).Scan(&st); err != nil {
		t.Fatalf("chat %d: %v", tgID, err)
	}
	return st
}

func (e *env) dbID(t *testing.T, tgID int64) int64 {
	t.Helper()
	var id int64
	if err := e.svc.DB.QueryRow(e.ctx, `SELECT id FROM telegram_chats WHERE chat_id = $1`, tgID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) activate(t *testing.T, tgID int64, types ...string) int64 {
	t.Helper()
	id := e.dbID(t, tgID)
	if _, err := e.svc.DB.Exec(e.ctx, `UPDATE telegram_chats SET status = 'active', activated_at = now() - interval '1 hour' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	for _, ty := range types {
		if _, err := e.svc.DB.Exec(e.ctx, `INSERT INTO telegram_chat_types (chat_id, report_type) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, ty); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestChatLifecycle(t *testing.T) {
	e := setup(t)
	grp := Chat{ID: -9000001, Type: "group", Title: "Rahbarlar"}
	priv := Chat{ID: 900001, Type: "private", FirstName: "Ali", LastName: "Valiyev"}
	user := &User{ID: 5, FirstName: "Admin"}

	mc := func(c Chat, status string) Update {
		u := Update{MyChatMember: &ChatMemberUpdated{Chat: c, From: user}}
		u.MyChatMember.NewChatMember.Status = status
		return u
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.svc.HandleUpdate(e.ctx, mc(grp, "member")))
	if e.chatStatus(t, grp.ID) != "pending" {
		t.Fatal("yangi guruh pending bo'lishi kerak")
	}
	must(e.svc.HandleUpdate(e.ctx, Update{Message: &Message{Chat: priv, From: &User{FirstName: "Ali"}}}))
	var title string
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT title FROM telegram_chats WHERE chat_id = $1`, priv.ID).Scan(&title)
	if e.chatStatus(t, priv.ID) != "pending" || title != "Ali Valiyev" {
		t.Fatalf("shaxsiy chat: %q", title)
	}
	must(e.svc.HandleUpdate(e.ctx, Update{Message: &Message{Chat: Chat{ID: grp.ID, Type: "group"}, NewChatTitle: "Rahbarlar 2"}}))
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT title FROM telegram_chats WHERE chat_id = $1`, grp.ID).Scan(&title)
	if title != "Rahbarlar 2" {
		t.Fatalf("nom yangilanmadi: %q", title)
	}
	must(e.svc.HandleUpdate(e.ctx, mc(Chat{ID: -9000099, Type: "channel", Title: "Kanal"}, "administrator")))
	var n int
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT count(*) FROM telegram_chats WHERE chat_id = -9000099`).Scan(&n)
	if n != 0 {
		t.Fatal("kanallar qo'llab-quvvatlanmaydi")
	}

	// faollashtirilgan guruh chiqarilsa: removed; sozlamalar saqlanadi; qayta qo'shilsa pending
	e.activate(t, grp.ID, TypeHourly)
	must(e.svc.HandleUpdate(e.ctx, mc(grp, "kicked")))
	if e.chatStatus(t, grp.ID) != "removed" {
		t.Fatal("removed bo'lishi kerak")
	}
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT count(*) FROM telegram_chat_types WHERE chat_id = $1`, e.dbID(t, grp.ID)).Scan(&n)
	if n != 1 {
		t.Fatal("turlar saqlanishi kerak")
	}
	must(e.svc.HandleUpdate(e.ctx, mc(grp, "member")))
	if e.chatStatus(t, grp.ID) != "pending" {
		t.Fatal("qayta qo'shilganda pending")
	}
	// shaxsiy chat botni bloklasa: blocked
	must(e.svc.HandleUpdate(e.ctx, mc(priv, "kicked")))
	if e.chatStatus(t, priv.ID) != "blocked" {
		t.Fatal("blocked bo'lishi kerak")
	}
	// supergroup'ga ko'chish
	must(e.svc.HandleUpdate(e.ctx, Update{Message: &Message{Chat: grp, MigrateToChatID: -9000555}}))
	if e.chatStatus(t, -9000555) != "pending" {
		t.Fatal("chat id ko'chirilmadi")
	}
	_, _ = e.svc.DB.Exec(e.ctx, `DELETE FROM telegram_chats WHERE chat_id = -9000555`)
}

func TestPollLoopRegistersAndAdvancesOffset(t *testing.T) {
	e := setup(t)
	mc := Update{UpdateID: 10, MyChatMember: &ChatMemberUpdated{Chat: Chat{ID: -9000010, Type: "supergroup", Title: "Poll guruh"}}}
	mc.MyChatMember.NewChatMember.Status = "member"
	e.fk.updates = []Update{mc}
	ctx, cancel := context.WithTimeout(e.ctx, 2500*time.Millisecond)
	defer cancel()
	go e.svc.pollLoop(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		_ = e.svc.DB.QueryRow(e.ctx, `SELECT count(*) FROM telegram_chats WHERE chat_id = -9000010`).Scan(&n)
		e.fk.mu.Lock()
		offs := append([]int64(nil), e.fk.offsets...)
		e.fk.mu.Unlock()
		if n == 1 && len(offs) >= 2 && offs[len(offs)-1] == 11 {
			if e.svc.Status().Bot != "mes_test_bot" {
				t.Fatalf("bot nomi: %q", e.svc.Status().Bot)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("polling chatni ro'yxatga olmadi yoki offset oshmadi")
}

func TestOutboxSending(t *testing.T) {
	e := setup(t)
	mk := func(id int64) int64 {
		_, err := e.svc.DB.Exec(e.ctx, `INSERT INTO telegram_chats (chat_id, kind, title) VALUES ($1, 'group', 'T')`, id)
		if err != nil {
			t.Fatal(err)
		}
		return e.dbID(t, id)
	}
	pending, active := mk(-9000020), mk(-9000021)
	e.activate(t, -9000021, TypeHourly)

	// pending chatga hech narsa yuborilmaydi
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.svc.Enqueue(e.ctx, pending, TypeHourly, "k1", "pending uchun"))
	must(e.svc.Enqueue(e.ctx, active, TypeHourly, "k1", "salom"))
	must(e.svc.Enqueue(e.ctx, active, TypeHourly, "k1", "salom (takror)")) // dedupe
	e.svc.SendBatch(e.ctx)
	if got := e.fk.sentTo(-9000020); len(got) != 0 {
		t.Fatalf("pending chatga yuborildi: %v", got)
	}
	if got := e.fk.sentTo(-9000021); len(got) != 1 || got[0] != "salom" {
		t.Fatalf("faol chat: %v", got)
	}
	var st string
	var last *time.Time
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT status FROM telegram_outbox WHERE chat_id = $1`, active).Scan(&st)
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT last_sent_at FROM telegram_chats WHERE id = $1`, active).Scan(&last)
	if st != "sent" || last == nil {
		t.Fatalf("holat: %s %v", st, last)
	}

	// chunk: uzun matn bir nechta xabarga bo'linadi
	long := strings.Repeat("qator uzun matn uchun bir necha so'z\n", 200)
	must(e.svc.Enqueue(e.ctx, active, TypeShift, "long", long))
	var parts int
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT count(*) FROM telegram_outbox WHERE chat_id = $1 AND dedupe_key LIKE 'long:%'`, active).Scan(&parts)
	if parts < 2 {
		t.Fatalf("matn bo'linmadi: %d", parts)
	}

	// tezlik chegarasi: daqiqada ko'pi bilan 18 ta
	for i := 0; i < 25; i++ {
		must(e.svc.Enqueue(e.ctx, active, TypeHourly, fmt.Sprintf("bulk-%d", i), fmt.Sprintf("m%d", i)))
	}
	for i := 0; i < 3; i++ {
		e.svc.SendBatch(e.ctx)
	}
	if n := len(e.fk.sentTo(-9000021)); n > perChatPerMinute {
		t.Fatalf("tezlik chegarasi buzildi: %d", n)
	}
	var queued int
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT count(*) FROM telegram_outbox WHERE chat_id = $1 AND status = 'queued'`, active).Scan(&queued)
	if queued == 0 {
		t.Fatal("qolganlari navbatda turishi kerak")
	}
}

func TestSendErrors(t *testing.T) {
	e := setup(t)
	mk := func(id int64, kind string) int64 {
		if _, err := e.svc.DB.Exec(e.ctx, `INSERT INTO telegram_chats (chat_id, kind, title) VALUES ($1, $2, 'T')`, id, kind); err != nil {
			t.Fatal(err)
		}
		return e.activate(t, id, TypeHourly)
	}
	c429, c403, c500, c400 := mk(-9000030, "group"), mk(-9000031, "group"), mk(-9000032, "group"), mk(-9000033, "group")
	e.fk.failWith = func(chat int64) (int, string, int) {
		switch chat {
		case -9000030:
			return 429, "Too Many Requests: retry after 7", 7
		case -9000031:
			return 403, "Forbidden: bot was kicked from the group chat", 0
		case -9000032:
			return 502, "Bad Gateway", 0
		case -9000033:
			return 400, "Bad Request: message is too long", 0
		}
		return 0, "", 0
	}
	for _, c := range []int64{c429, c403, c500, c400} {
		if err := e.svc.Enqueue(e.ctx, c, TypeHourly, "e1", "xabar"); err != nil {
			t.Fatal(err)
		}
	}
	e.svc.SendBatch(e.ctx)
	row := func(c int64) (status string, attempts int, wait float64) {
		_ = e.svc.DB.QueryRow(e.ctx, `SELECT status, attempts, EXTRACT(EPOCH FROM (next_attempt - now())) FROM telegram_outbox WHERE chat_id = $1`, c).Scan(&status, &attempts, &wait)
		return
	}
	if s, a, w := row(c429); s != "queued" || a != 0 || w < 4 || w > 8 {
		t.Fatalf("429: %s %d %.1f", s, a, w)
	}
	if s, _, _ := row(c403); s != "failed" || e.chatStatus(t, -9000031) != "removed" {
		t.Fatalf("403: %s %s", s, e.chatStatus(t, -9000031))
	}
	if s, a, w := row(c500); s != "queued" || a != 1 || w < 3 {
		t.Fatalf("5xx qayta urinish (eskirmaydi): %s %d %.1f", s, a, w)
	}
	if s, _, _ := row(c400); s != "failed" {
		t.Fatalf("400: %s", s)
	}
	var lastErr string
	_ = e.svc.DB.QueryRow(e.ctx, `SELECT last_error FROM telegram_chats WHERE id = $1`, c500).Scan(&lastErr)
	if lastErr == "" || strings.Contains(lastErr, "TESTTOKEN") {
		t.Fatalf("oxirgi xato: %q", lastErr)
	}
}

func TestScanEvents(t *testing.T) {
	e := setup(t)
	db := e.svc.DB
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var userA, userB, line, prod, item int64
	must(db.QueryRow(e.ctx, `INSERT INTO users (login, password_hash, first_name) VALUES ('tgua', 'x', 'Ali') RETURNING id`).Scan(&userA))
	must(db.QueryRow(e.ctx, `INSERT INTO users (login, password_hash, first_name) VALUES ('tgub', 'x', 'Vali') RETURNING id`).Scan(&userB))
	must(db.QueryRow(e.ctx, `INSERT INTO lines (code, name) VALUES ('TG-1', 'Telegram liniya') RETURNING id`).Scan(&line))
	must(db.QueryRow(e.ctx, `INSERT INTO products (name, prefix) VALUES ('TG model', 'TGM') RETURNING id`).Scan(&prod))
	defer func() {
		for _, q := range []string{
			`DELETE FROM labels WHERE line_id = $1`, `DELETE FROM runs WHERE line_id = $1`, `DELETE FROM handover_events WHERE handover_id IN (SELECT id FROM handovers WHERE line_id = $1)`,
			`DELETE FROM handovers WHERE line_id = $1`, `DELETE FROM plan_items WHERE line_id = $1`, `DELETE FROM line_sessions WHERE line_id = $1`, `DELETE FROM lines WHERE id = $1`,
		} {
			_, _ = db.Exec(e.ctx, q, line)
		}
		_, _ = db.Exec(e.ctx, `DELETE FROM products WHERE id = $1`, prod)
		_, _ = db.Exec(e.ctx, `DELETE FROM users WHERE id IN ($1, $2)`, userA, userB)
	}()

	now := time.Now().In(e.loc)
	// kecha 1-smena (08:00–20:00): reja 10, 4 ta label
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, e.loc).AddDate(0, 0, -1)
	must(db.QueryRow(e.ctx, `INSERT INTO plan_items (line_id, plan_date, shift_no, product_id, planned_qty) VALUES ($1, $2, 1, $3, 10) RETURNING id`, line, day, prod).Scan(&item))
	var s1, s2, run int64
	must(db.QueryRow(e.ctx, `INSERT INTO line_sessions (line_id, operator_id, started_at, ended_at, end_reason) VALUES ($1, $2, $3, $4, 'shift_end') RETURNING id`, line, userA, day.Add(9*time.Hour), day.Add(20*time.Hour)).Scan(&s1))
	must(db.QueryRow(e.ctx, `INSERT INTO runs (plan_item_id, line_id, session_id, started_at) VALUES ($1, $2, $3, $4) RETURNING id`, item, line, s1, day.Add(9*time.Hour)).Scan(&run))
	for i := 0; i < 4; i++ {
		_, err := db.Exec(e.ctx, `INSERT INTO labels (run_id, line_id, product_id, serial, name_snapshot, prefix_snapshot, operator_id, status, printed_at)
			VALUES ($1, $2, $3, $4, 'TG model', 'TGM', $5, 'printed', $6)`, run, line, prod, fmt.Sprintf("TGSERIAL%d", i), userA, day.Add(10*time.Hour+time.Duration(i)*time.Minute))
		must(err)
	}
	must(db.QueryRow(e.ctx, `INSERT INTO line_sessions (line_id, operator_id, started_at) VALUES ($1, $2, $3) RETURNING id`, line, userB, day.Add(20*time.Hour+5*time.Minute)).Scan(&s2))
	var ho int64
	must(db.QueryRow(e.ctx, `INSERT INTO handovers (line_id, from_session_id, to_session_id, status, equipment_status, started_at, closed_at) VALUES ($1, $2, $3, 'accepted', 'ok', $4, $5) RETURNING id`,
		line, s1, s2, now.Add(-2*time.Hour), now.Add(-time.Hour)).Scan(&ho))

	// chatlar: hammasi (A), faqat soatlik (B), keyinroq obuna bo'lgan (C)
	for _, id := range []int64{-9000040, -9000041, -9000042} {
		_, err := db.Exec(e.ctx, `INSERT INTO telegram_chats (chat_id, kind, title) VALUES ($1, 'group', 'T')`, id)
		must(err)
	}
	a := e.activate(t, -9000040, TypeSession, TypeHourly, TypeShift, TypeHandover, TypePlan)
	b := e.activate(t, -9000041, TypeHourly)
	c := e.activate(t, -9000042, TypeSession, TypeShift)
	_, err := db.Exec(e.ctx, `UPDATE telegram_chats SET activated_at = now() + interval '1 minute' WHERE id = $1`, c)
	must(err)
	_, err = db.Exec(e.ctx, `UPDATE telegram_chats SET activated_at = now() - interval '72 hours' WHERE id IN ($1, $2)`, a, b)
	must(err)

	e.svc.Scan(e.ctx, now)
	count := func(chat int64, typ string) int {
		var n int
		_ = db.QueryRow(e.ctx, `SELECT count(*) FROM telegram_outbox WHERE chat_id = $1 AND report_type = $2`, chat, typ).Scan(&n)
		return n
	}
	body := func(chat int64, keyLike string) string {
		var s string
		_ = db.QueryRow(e.ctx, `SELECT body FROM telegram_outbox WHERE chat_id = $1 AND dedupe_key LIKE $2 ORDER BY id LIMIT 1`, chat, keyLike).Scan(&s)
		return s
	}
	if n := count(a, TypeSession); n != 3 { // 2 ta kirdi + 1 ta chiqdi
		t.Fatalf("sessiya xabarlari: %d", n)
	}
	if !strings.Contains(body(a, fmt.Sprintf("sess-in-%d", s1)), "Kirdi: Ali") || !strings.Contains(body(a, fmt.Sprintf("sess-out-%d", s1)), "smena tugadi (avtomatik)") {
		t.Fatalf("sessiya matni: %q / %q", body(a, "sess-in-%"), body(a, "sess-out-%"))
	}
	if n := count(a, TypeHandover); n != 3 { // topshirish boshlandi, qabul qilindi, smena almashinuvi
		t.Fatalf("topshirish xabarlari: %d", n)
	}
	if !strings.Contains(body(a, "shiftchg-%"), "Vali liniyani qabul qildi") || !strings.Contains(body(a, "ho-acc-%"), "Ali → Vali") {
		t.Fatalf("topshirish matni: %q / %q", body(a, "shiftchg-%"), body(a, "ho-acc-%"))
	}
	if n := count(a, TypeHourly); n != 6 { // so'nggi 6 soat
		t.Fatalf("soatlik: %d", n)
	}
	if !strings.Contains(body(a, "hourly-%"), "Telegram liniya: 0 ta") {
		t.Fatalf("soatlik matn (0 ta ko'rsatilishi kerak): %q", body(a, "hourly-%"))
	}
	if sb := body(a, "shift-%"); !strings.Contains(sb, "TGM TG model: 4 ta") || !strings.Contains(sb, "Jami: 4 ta") {
		t.Fatalf("smena hisoboti: %q", sb)
	}
	if pb := body(a, "plan-%"); !strings.Contains(pb, "reja 10, fakt 4 (40%) — bajarilmadi") {
		t.Fatalf("reja bajarilishi: %q", pb)
	}
	if n := count(b, TypeHourly); n != 6 || count(b, TypeSession) != 0 {
		t.Fatalf("faqat soatlik chat: %d", n)
	}
	if count(c, TypeSession)+count(c, TypeShift) != 0 {
		t.Fatal("keyin obuna bo'lgan chatga eski hodisalar yuborilmasligi kerak")
	}
	// takroriy skaner xabarlarni ko'paytirmaydi
	var before, after int
	_ = db.QueryRow(e.ctx, `SELECT count(*) FROM telegram_outbox`).Scan(&before)
	e.svc.Scan(e.ctx, now)
	e.svc.seen = map[string]time.Time{} // xotirani tashlab, bazadagi dedupe'ni tekshiramiz
	e.svc.Scan(e.ctx, now)
	_ = db.QueryRow(e.ctx, `SELECT count(*) FROM telegram_outbox`).Scan(&after)
	if before != after {
		t.Fatalf("dedupe buzildi: %d -> %d", before, after)
	}
}

func TestSystemAlerts(t *testing.T) {
	e := setup(t)
	db := e.svc.DB
	clean := func() { _, _ = db.Exec(e.ctx, `DELETE FROM system_alerts WHERE key LIKE 'test:%'`) }
	clean()
	t.Cleanup(clean)
	for _, id := range []int64{-9000050, -9000051} {
		if _, err := db.Exec(e.ctx, `INSERT INTO telegram_chats (chat_id, kind, title) VALUES ($1, 'group', 'T')`, id); err != nil {
			t.Fatal(err)
		}
	}
	a := e.activate(t, -9000050, TypeSystem)
	b := e.activate(t, -9000051, TypeHourly) // tizim turini olmagan chat
	_, _ = db.Exec(e.ctx, `UPDATE telegram_chats SET activated_at = now() - interval '72 hours' WHERE id IN ($1, $2)`, a, b)

	var cur []Alert
	e.svc.Alerts = func(context.Context) []Alert { return cur }
	msgs := func() []string {
		rows, err := db.Query(e.ctx, `SELECT body FROM telegram_outbox WHERE chat_id = $1 AND report_type = 'system' ORDER BY id`, a)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			out = append(out, s)
		}
		return out
	}
	now := time.Now().In(e.loc)
	at := func(min int) time.Time { return now.Add(time.Duration(min) * time.Minute) }

	// 1) bir martalik ko'rinish (titrash): xabar yo'q
	cur = []Alert{{Key: "test:flap", Severity: "warning", Text: "Titrovchi"}}
	e.svc.CheckAlerts(e.ctx, at(0))
	cur = nil
	e.svc.CheckAlerts(e.ctx, at(1))
	e.svc.CheckAlerts(e.ctx, at(2))
	if n := len(msgs()); n != 0 {
		t.Fatalf("titrovchi ogohlantirish uchun xabar yuborildi: %v", msgs())
	}

	// 2) barqaror ogohlantirish: 2-tekshiruvda bitta xabar, keyin takrorlanmaydi
	cur = []Alert{{Key: "test:disk", Severity: "critical", Text: "Diskda joy juda kam: D: — 3 GB (2%)"}}
	e.svc.CheckAlerts(e.ctx, at(3))
	if n := len(msgs()); n != 0 {
		t.Fatalf("birinchi tekshiruvdayoq xabar: %d", n)
	}
	e.svc.CheckAlerts(e.ctx, at(4))
	e.svc.CheckAlerts(e.ctx, at(5))
	e.svc.CheckAlerts(e.ctx, at(6))
	m := msgs()
	if len(m) != 1 || !strings.Contains(m[0], "🚨 Jiddiy ogohlantirish: Diskda joy juda kam") {
		t.Fatalf("ogohlantirish xabari: %v", m)
	}

	// 3) 24 soatdan keyin eslatma
	_, _ = db.Exec(e.ctx, `UPDATE system_alerts SET last_notified_at = $2 WHERE key = $1`, "test:disk", at(6).Add(-25*time.Hour))
	e.svc.CheckAlerts(e.ctx, at(7))
	m = msgs()
	if len(m) != 2 || !strings.Contains(m[1], "Hali bartaraf etilmagan") {
		t.Fatalf("eslatma: %v", m)
	}
	e.svc.CheckAlerts(e.ctx, at(8))
	if len(msgs()) != 2 {
		t.Fatal("eslatma darhol takrorlandi")
	}

	// 4) bartaraf bo'lsa: 2 ketma-ket tekshiruvdan keyin "Tiklandi"
	cur = nil
	e.svc.CheckAlerts(e.ctx, at(9))
	if len(msgs()) != 2 {
		t.Fatal("tiklanish birinchi tekshiruvdayoq e'lon qilindi")
	}
	e.svc.CheckAlerts(e.ctx, at(10))
	m = msgs()
	if len(m) != 3 || !strings.Contains(m[2], "✅ Tiklandi: Diskda joy juda kam") {
		t.Fatalf("tiklandi xabari: %v", m)
	}
	e.svc.CheckAlerts(e.ctx, at(11))
	if len(msgs()) != 3 {
		t.Fatal("tiklandi xabari takrorlandi")
	}

	// 5) qayta paydo bo'lsa yangi ogohlantirish sifatida xabar beriladi
	cur = []Alert{{Key: "test:disk", Severity: "warning", Text: "Diskda joy kam"}}
	e.svc.CheckAlerts(e.ctx, at(12))
	e.svc.CheckAlerts(e.ctx, at(13))
	m = msgs()
	if len(m) != 4 || !strings.Contains(m[3], "⚠️ Ogohlantirish: Diskda joy kam") {
		t.Fatalf("qayta paydo bo'lish: %v", m)
	}

	// 6) tizim turini tanlamagan chatga hech narsa kelmaydi
	var other int
	_ = db.QueryRow(e.ctx, `SELECT count(*) FROM telegram_outbox WHERE chat_id = $1 AND report_type = 'system'`, b).Scan(&other)
	if other != 0 {
		t.Fatalf("boshqa chatga yuborildi: %d", other)
	}
}
