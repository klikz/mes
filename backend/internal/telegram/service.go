package telegram

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"mes/internal/reports"
)

// Hisobot turlari (REJA.md 12.4).
const (
	TypeSession  = "session"  // 1. operator liniyaga kirishi va chiqishi
	TypeHourly   = "hourly"   // 2. soatlik chiqarish
	TypeShift    = "shift"    // 3. smena hisoboti
	TypeHandover = "handover" // 4. topshirish va qabul qilish
	TypePlan     = "plan"     // 5. reja bajarilishi
)

type TypeInfo struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	When  string `json:"when"`
}

var Types = []TypeInfo{
	{TypeSession, "Operator liniyaga kirishi va chiqishi", "Seans ochilganda va yopilganda"},
	{TypeHourly, "Soatlik chiqarish", "Har soat boshida: o'tgan soatda har liniyadan chiqarilgani"},
	{TypeShift, "Smena hisoboti", "Smena tugagach: har liniya bo'yicha qaysi mahsulotdan qancha"},
	{TypeHandover, "Smena topshirish va qabul qilish", "Topshirish, qabul qilish, bekor qilish, smena almashinuvi"},
	{TypePlan, "Reja bajarilishi", "Smena tugagach: reja, fakt, foiz, bajarildi/bajarilmadi"},
	{TypeSystem, "Tizim ogohlantirishlari", "Disk to'lishi, zaxira nusxa muammosi, printer xatolari (paydo bo'lganda, tiklanganda va har 24 soatda eslatma)"},
}

func ValidType(k string) bool {
	for _, t := range Types {
		if t.Key == k {
			return true
		}
	}
	return false
}

type Service struct {
	DB  *pgxpool.Pool
	Loc *time.Location
	Log zerolog.Logger
	Rep *reports.Service
	Cli *Client // token bo'lmasa nil: bot o'chirilgan

	// Alerts hozir amal qilayotgan tizim ogohlantirishlarini qaytaradi (httpapi beradi); nil bo'lishi mumkin.
	Alerts func(ctx context.Context) []Alert

	poke chan struct{}

	mu         sync.Mutex
	botName    string
	pollErr    string
	pollOK     time.Time
	seen       map[string]time.Time
	alertState map[string]*alertSeen
	sentTimes  map[int64][]time.Time
}

func New(db *pgxpool.Pool, loc *time.Location, log zerolog.Logger, rep *reports.Service, token, apiURL string) *Service {
	s := &Service{DB: db, Loc: loc, Log: log, Rep: rep, poke: make(chan struct{}, 1), seen: map[string]time.Time{}, sentTimes: map[int64][]time.Time{}}
	if token != "" {
		s.Cli = NewClient(token, apiURL)
	}
	return s
}

// Poke hodisa bo'lganini bildiradi: skaner tezroq ishlaydi.
func (s *Service) Poke() {
	if s == nil {
		return
	}
	select {
	case s.poke <- struct{}{}:
	default:
	}
}

// Status bot holati (web sahifa uchun).
type Status struct {
	TokenSet bool      `json:"token_set"`
	Bot      string    `json:"bot"`
	PollOK   time.Time `json:"poll_ok"`
	PollErr  string    `json:"poll_error"`
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{TokenSet: s.Cli != nil, Bot: s.botName, PollOK: s.pollOK, PollErr: s.pollErr}
}

func (s *Service) setPoll(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.pollErr, s.pollOK = "", time.Now()
		return
	}
	s.pollErr = err.Error()
}

// Run uchta ishchini ishga tushiradi: yangilanishlarni olish, navbatni yuborish va hisobot hodisalarini skanerlash.
// Token bo'lmasa, faqat navbat/skaner o'chiq (hech narsa yuborib bo'lmaydi), shuning uchun darhol qaytadi.
func (s *Service) Run(ctx context.Context) {
	if s.Cli == nil {
		s.Log.Warn().Msg("TELEGRAM_BOT_TOKEN belgilanmagan: Telegram bot o'chiq")
		<-ctx.Done() // token qo'shilgach server qayta ishga tushiriladi; ishchi qayta-qayta ishga tushmasligi uchun kutamiz
		return
	}
	go s.pollLoop(ctx)
	go s.senderLoop(ctx)
	s.scanLoop(ctx)
}

func (s *Service) pollLoop(ctx context.Context) {
	if me, err := s.Cli.GetMe(ctx); err != nil {
		s.setPoll(err)
		s.Log.Error().Err(err).Msg("telegram getMe")
	} else {
		s.mu.Lock()
		s.botName = me.Username
		s.mu.Unlock()
	}
	var offset int64
	backoff := time.Second
	for ctx.Err() == nil {
		ups, err := s.Cli.GetUpdates(ctx, offset, 25)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.setPoll(err)
			s.Log.Warn().Err(err).Msg("telegram getUpdates")
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		s.setPoll(nil)
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if err := s.HandleUpdate(ctx, u); err != nil {
				s.Log.Error().Err(err).Int64("update", u.UpdateID).Msg("telegram yangilanishini qayta ishlab bo'lmadi")
			}
		}
	}
}

func chatTitle(c Chat) string {
	if c.Title != "" {
		return c.Title
	}
	return strings.TrimSpace(c.FirstName + " " + c.LastName)
}

func userName(u *User) string {
	if u == nil {
		return ""
	}
	n := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if u.Username != "" {
		n += " (@" + u.Username + ")"
	}
	return n
}

// HandleUpdate bitta yangilanishni qayta ishlaydi (chatni ro'yxatga olish, nomni yangilash, chiqarilishi, ko'chishi).
// Yangi chat har doim `pending` bo'ladi: admin tasdiqlamaguncha hech narsa yuborilmaydi (REJA.md 12.2).
func (s *Service) HandleUpdate(ctx context.Context, u Update) error {
	switch {
	case u.MyChatMember != nil:
		m := u.MyChatMember
		if m.Chat.Type == "channel" {
			return nil
		}
		switch m.NewChatMember.Status {
		case "member", "administrator", "creator":
			return s.upsertChat(ctx, m.Chat, userName(m.From))
		case "left", "kicked":
			st := "removed"
			if m.Chat.Type == "private" {
				st = "blocked"
			}
			_, err := s.DB.Exec(ctx, `UPDATE telegram_chats SET status = $2, activated_at = NULL WHERE chat_id = $1`, m.Chat.ID, st)
			return err
		}
	case u.Message != nil:
		m := u.Message
		if m.MigrateToChatID != 0 {
			_, err := s.DB.Exec(ctx, `UPDATE telegram_chats SET chat_id = $2, kind = 'supergroup' WHERE chat_id = $1`, m.Chat.ID, m.MigrateToChatID)
			return err
		}
		if m.NewChatTitle != "" {
			_, err := s.DB.Exec(ctx, `UPDATE telegram_chats SET title = $2 WHERE chat_id = $1`, m.Chat.ID, m.NewChatTitle)
			return err
		}
		if m.Chat.Type == "private" {
			return s.upsertChat(ctx, m.Chat, userName(m.From))
		}
	}
	return nil
}

func (s *Service) upsertChat(ctx context.Context, c Chat, addedBy string) error {
	if c.Type != "private" && c.Type != "group" && c.Type != "supergroup" {
		return nil
	}
	_, err := s.DB.Exec(ctx, `
		INSERT INTO telegram_chats (chat_id, kind, title, username, added_by) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (chat_id) DO UPDATE SET kind = EXCLUDED.kind, title = EXCLUDED.title, username = EXCLUDED.username,
			status = CASE WHEN telegram_chats.status IN ('removed', 'blocked') THEN 'pending' ELSE telegram_chats.status END`,
		c.ID, c.Type, chatTitle(c), c.Username, addedBy)
	return err
}

// ---------- xabar navbati ----------

const maxMessage = 3800

// chunkText uzun matnni qator chegarasida bo'laklarga ajratadi (Telegram chegarasi 4096).
func chunkText(s string) []string {
	if len(s) <= maxMessage {
		return []string{s}
	}
	var out []string
	var cur strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if cur.Len()+len(line)+1 > maxMessage && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
		cur.WriteString(line)
		cur.WriteString("\n")
	}
	if cur.Len() > 0 {
		out = append(out, strings.TrimRight(cur.String(), "\n"))
	}
	return out
}

// Enqueue chatga (ichki id) xabarni navbatga qo'yadi; dedupeKey bir xil hodisani takrorlamaydi.
func (s *Service) Enqueue(ctx context.Context, chatID int64, reportType, key, body string) error {
	parts := chunkText(body)
	for i, p := range parts {
		k := key
		if len(parts) > 1 {
			k = fmt.Sprintf("%s:%d", key, i+1)
			p = fmt.Sprintf("(%d/%d)\n%s", i+1, len(parts), p)
		}
		if _, err := s.DB.Exec(ctx, `
			INSERT INTO telegram_outbox (chat_id, report_type, body, dedupe_key) VALUES ($1, $2, $3, NULLIF($4, ''))
			ON CONFLICT (chat_id, dedupe_key) WHERE dedupe_key IS NOT NULL DO NOTHING`, chatID, reportType, p, k); err != nil {
			return err
		}
	}
	return nil
}

func backoffFor(attempts int) time.Duration {
	d := 5 * time.Second
	for i := 0; i < attempts && d < 10*time.Minute; i++ {
		d *= 2
	}
	if d > 10*time.Minute {
		d = 10 * time.Minute
	}
	return d
}

const perChatPerMinute = 18 // Telegram: guruhga daqiqada ~20 xabar

func (s *Service) allowSend(chat int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	list := s.sentTimes[chat][:0:0]
	for _, t := range s.sentTimes[chat] {
		if now.Sub(t) < time.Minute {
			list = append(list, t)
		}
	}
	s.sentTimes[chat] = list
	return len(list) < perChatPerMinute
}

func (s *Service) noteSent(chat int64) {
	s.mu.Lock()
	s.sentTimes[chat] = append(s.sentTimes[chat], time.Now())
	s.mu.Unlock()
}

func (s *Service) senderLoop(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.SendBatch(ctx)
		}
	}
}

// SendBatch navbatdagi tayyor xabarlarni yuboradi (tartib bilan). Eskirish muddati yo'q: internet tiklangach hammasi ketadi.
func (s *Service) SendBatch(ctx context.Context) {
	if s.Cli == nil {
		return
	}
	// faol bo'lmay qolgan (chiqarilgan/bloklangan) chatlarning xabarlari yuborilmaydi
	_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox o SET status = 'failed', error = 'chat faol emas (chiqarilgan yoki bloklangan)'
		FROM telegram_chats c WHERE c.id = o.chat_id AND o.status = 'queued' AND c.status IN ('removed', 'blocked')`)
	rows, err := s.DB.Query(ctx, `
		SELECT o.id, o.chat_id, c.chat_id, c.kind, o.body, o.attempts
		FROM telegram_outbox o JOIN telegram_chats c ON c.id = o.chat_id
		WHERE o.status = 'queued' AND o.next_attempt <= now() AND c.status = 'active' ORDER BY o.id LIMIT 30`)
	if err != nil {
		s.Log.Error().Err(err).Msg("telegram navbati")
		return
	}
	type item struct {
		id, dbChat, tgChat int64
		kind, body         string
		attempts           int
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.dbChat, &it.tgChat, &it.kind, &it.body, &it.attempts); err != nil {
			rows.Close()
			return
		}
		items = append(items, it)
	}
	rows.Close()
	blockedChats := map[int64]bool{}
	for _, it := range items {
		if ctx.Err() != nil {
			return
		}
		if blockedChats[it.dbChat] || !s.allowSend(it.tgChat) {
			continue
		}
		err := s.Cli.SendMessage(ctx, it.tgChat, it.body)
		if err == nil {
			s.noteSent(it.tgChat)
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox SET status = 'sent', sent_at = now(), attempts = attempts + 1, error = '' WHERE id = $1`, it.id)
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_chats SET last_sent_at = now(), last_error = '' WHERE id = $1`, it.dbChat)
			time.Sleep(60 * time.Millisecond)
			continue
		}
		s.onSendError(ctx, it.id, it.dbChat, it.kind, it.attempts, err)
		blockedChats[it.dbChat] = true
	}
}

func (s *Service) onSendError(ctx context.Context, outboxID, chatID int64, kind string, attempts int, err error) {
	msg := err.Error()
	var api *APIError
	if errors.As(err, &api) {
		switch {
		case api.Code == 429:
			wait := time.Duration(api.RetryAfter) * time.Second
			if wait <= 0 {
				wait = 30 * time.Second
			}
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox SET next_attempt = now() + $2 * interval '1 second', error = $3 WHERE id = $1`, outboxID, int(wait.Seconds()), msg)
			return
		case api.Code == 403:
			st := "removed"
			if kind == "private" {
				st = "blocked"
			}
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_chats SET status = $2, last_error = $3 WHERE id = $1`, chatID, st, msg)
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox SET status = 'failed', error = $2 WHERE id = $1`, outboxID, msg)
			return
		case api.Code == 400 && strings.Contains(strings.ToLower(api.Description), "chat not found"):
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_chats SET status = 'removed', last_error = $2 WHERE id = $1`, chatID, msg)
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox SET status = 'failed', error = $2 WHERE id = $1`, outboxID, msg)
			return
		case api.Code >= 400 && api.Code < 500:
			// qayta urinish foyda bermaydi (masalan, matn noto'g'ri)
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox SET status = 'failed', error = $2 WHERE id = $1`, outboxID, msg)
			_, _ = s.DB.Exec(ctx, `UPDATE telegram_chats SET last_error = $2 WHERE id = $1`, chatID, msg)
			return
		}
	}
	// tarmoq xatosi yoki 5xx: eskirmaydi, kutish vaqti oshib boradi
	_, _ = s.DB.Exec(ctx, `UPDATE telegram_outbox SET attempts = attempts + 1, next_attempt = now() + $2 * interval '1 second', error = $3 WHERE id = $1`,
		outboxID, int(backoffFor(attempts).Seconds()), msg)
	_, _ = s.DB.Exec(ctx, `UPDATE telegram_chats SET last_error = $2 WHERE id = $1`, chatID, msg)
}
