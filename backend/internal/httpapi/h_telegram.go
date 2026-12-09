package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/telegram"
)

type tgChatDTO struct {
	ID         int64      `json:"id"`
	ChatID     int64      `json:"chat_id"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	Username   string     `json:"username"`
	Status     string     `json:"status"`
	AddedBy    string     `json:"added_by"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSentAt *time.Time `json:"last_sent_at"`
	LastError  string     `json:"last_error"`
	Types      []string   `json:"types"`
	Queued     int        `json:"queued"`
}

func (s *Server) tgStatus(c *gin.Context) {
	var pending int
	_ = s.DB.QueryRow(c.Request.Context(), `SELECT count(*) FROM telegram_chats WHERE status = 'pending'`).Scan(&pending)
	c.JSON(http.StatusOK, gin.H{"bot": s.Tg.Status(), "types": telegram.Types, "pending": pending})
}

func (s *Server) tgChats(c *gin.Context) {
	ctx := c.Request.Context()
	rows, err := s.DB.Query(ctx, `
		SELECT c.id, c.chat_id, c.kind, c.title, c.username, c.status, c.added_by, c.created_at, c.last_sent_at, c.last_error,
		       COALESCE((SELECT array_agg(t.report_type ORDER BY t.report_type) FROM telegram_chat_types t WHERE t.chat_id = c.id), '{}'),
		       (SELECT count(*) FROM telegram_outbox o WHERE o.chat_id = c.id AND o.status = 'queued')
		FROM telegram_chats c ORDER BY (c.status = 'pending') DESC, c.created_at DESC`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []tgChatDTO{}
	for rows.Next() {
		var d tgChatDTO
		if err := rows.Scan(&d.ID, &d.ChatID, &d.Kind, &d.Title, &d.Username, &d.Status, &d.AddedBy, &d.CreatedAt, &d.LastSentAt, &d.LastError, &d.Types, &d.Queued); err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, d)
	}
	c.JSON(http.StatusOK, out)
}

type tgChatReq struct {
	Status *string   `json:"status"` // active | pending
	Types  *[]string `json:"types"`
}

// tgChatUpdate chatni faollashtiradi/to'xtatadi va hisobot turlarini belgilaydi. Faollashtirilgunga qadar hech narsa yuborilmaydi.
func (s *Server) tgChatUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req tgChatReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if req.Status != nil && *req.Status != "active" && *req.Status != "pending" {
		badRequest(c, "Holat 'active' yoki 'pending' bo'lishi kerak")
		return
	}
	if req.Types != nil {
		seen := map[string]bool{}
		for _, t := range *req.Types {
			if !telegram.ValidType(t) || seen[t] {
				badRequest(c, "Hisobot turi noto'g'ri: "+t)
				return
			}
			seen[t] = true
		}
	}
	ctx := c.Request.Context()
	var notFound, badState bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM telegram_chats WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
			if err == pgx.ErrNoRows {
				notFound = true
				return nil
			}
			return err
		}
		if status == "removed" || status == "blocked" {
			badState = true
			return nil
		}
		newStatus := status
		if req.Status != nil {
			newStatus = *req.Status
		}
		resub := newStatus == "active" && status != "active"
		if req.Types != nil {
			var have map[string]bool = map[string]bool{}
			rows, err := tx.Query(ctx, `SELECT report_type FROM telegram_chat_types WHERE chat_id = $1`, id)
			if err != nil {
				return err
			}
			for rows.Next() {
				var t string
				if err := rows.Scan(&t); err != nil {
					rows.Close()
					return err
				}
				have[t] = true
			}
			rows.Close()
			for _, t := range *req.Types {
				if !have[t] {
					resub = true // yangi tur qo'shildi: shundan keyingi hodisalar yuboriladi
				}
			}
			if _, err := tx.Exec(ctx, `DELETE FROM telegram_chat_types WHERE chat_id = $1`, id); err != nil {
				return err
			}
			for _, t := range *req.Types {
				if _, err := tx.Exec(ctx, `INSERT INTO telegram_chat_types (chat_id, report_type) VALUES ($1, $2)`, id, t); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE telegram_chats SET status = $2, activated_at = CASE WHEN $3 THEN now() ELSE activated_at END WHERE id = $1`, id, newStatus, resub); err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "telegram.chat.update", "telegram_chat", itoa(id), nil, req)
		return nil
	})
	switch {
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Chat topilmadi")
	case badState:
		fail(c, http.StatusConflict, "Bot bu chatdan chiqarilgan yoki bloklangan: bot qayta qo'shilganda chat yana ro'yxatga tushadi")
	default:
		s.Tg.Poke()
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// tgChatTest faol chatga test xabar yuboradi (navbat orqali).
func (s *Server) tgChatTest(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if !s.Tg.Status().TokenSet {
		fail(c, http.StatusConflict, "Bot tokeni serverda belgilanmagan (TELEGRAM_BOT_TOKEN)")
		return
	}
	ctx := c.Request.Context()
	var status, title string
	if err := s.DB.QueryRow(ctx, `SELECT status, title FROM telegram_chats WHERE id = $1`, id).Scan(&status, &title); err != nil {
		fail(c, http.StatusNotFound, "Chat topilmadi")
		return
	}
	if status != "active" {
		fail(c, http.StatusConflict, "Avval chatni faollashtiring")
		return
	}
	body := fmt.Sprintf("✅ Test xabar\n%s tizimi ulangan.\n%s", s.Cfg.OrgName, time.Now().In(s.Loc).Format("02.01.2006 15:04"))
	if err := s.Tg.Enqueue(ctx, id, "test", fmt.Sprintf("test-%d", time.Now().UnixNano()), body); err != nil {
		s.internal(c, err)
		return
	}
	s.audit(ctx, s.DB, cur(c).ID, "telegram.chat.test", "telegram_chat", itoa(id), nil, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// tgChatDelete chatni ro'yxatdan olib tashlaydi (navbatdagi xabarlari bilan); bot yana yozilsa, qaytadan `pending` bo'lib tushadi.
func (s *Server) tgChatDelete(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var found bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM telegram_outbox WHERE chat_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM telegram_chat_types WHERE chat_id = $1`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM telegram_chats WHERE id = $1`, id)
		found = tag.RowsAffected() > 0
		if found {
			s.audit(ctx, tx, cur(c).ID, "telegram.chat.delete", "telegram_chat", itoa(id), nil, nil)
		}
		return err
	})
	switch {
	case err != nil:
		s.internal(c, err)
	case !found:
		fail(c, http.StatusNotFound, "Chat topilmadi")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// tgOutbox oxirgi xabarlar navbati (kuzatish uchun).
func (s *Server) tgOutbox(c *gin.Context) {
	status := c.Query("status")
	rows, err := s.DB.Query(c.Request.Context(), `
		SELECT o.id, c.title, o.report_type, o.status, o.attempts, o.created_at, o.sent_at, o.next_attempt, o.error, left(o.body, 120)
		FROM telegram_outbox o JOIN telegram_chats c ON c.id = o.chat_id
		WHERE ($1 = '' OR o.status = $1) ORDER BY o.id DESC LIMIT 100`, status)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	type item struct {
		ID          int64      `json:"id"`
		Chat        string     `json:"chat"`
		Type        string     `json:"report_type"`
		Status      string     `json:"status"`
		Attempts    int        `json:"attempts"`
		CreatedAt   time.Time  `json:"created_at"`
		SentAt      *time.Time `json:"sent_at"`
		NextAttempt time.Time  `json:"next_attempt"`
		Error       string     `json:"error"`
		Preview     string     `json:"preview"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.Chat, &it.Type, &it.Status, &it.Attempts, &it.CreatedAt, &it.SentAt, &it.NextAttempt, &it.Error, &it.Preview); err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, it)
	}
	c.JSON(http.StatusOK, out)
}
