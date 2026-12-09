package httpapi

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/opflow"
)

// opFail opflow xatolarini javobga aylantiradi (ichki xatolar jurnalga yoziladi, mijozga umumiy xabar).
func (s *Server) opFail(c *gin.Context, err error) {
	var oe *opflow.OpError
	if errors.As(err, &oe) {
		if oe.Status >= 500 {
			s.Log.Error().Interface("detail", oe.Data).Str("path", c.Request.URL.Path).Msg("operator xatosi")
			fail(c, http.StatusInternalServerError, "Ichki xato yuz berdi")
			return
		}
		c.AbortWithStatusJSON(oe.Status, oe)
		return
	}
	s.internal(c, err)
}

type lineOnly struct {
	LineID int64 `json:"line_id"`
}

func (s *Server) opState(c *gin.Context) {
	lineID, ok := queryInt(c, "line_id")
	if !ok {
		return
	}
	sn, err := s.Op.Snapshot(c.Request.Context(), cur(c).ID, lineID)
	if err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, sn)
}

func (s *Server) opSessionStart(c *gin.Context) {
	var req lineOnly
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "Liniyani ko'rsating")
		return
	}
	resumed, err := s.Op.StartSession(c.Request.Context(), cur(c).ID, req.LineID)
	if err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "resumed": resumed})
}

func (s *Server) opSessionFinish(c *gin.Context) {
	var req lineOnly
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "Liniyani ko'rsating")
		return
	}
	if err := s.Op.FinishSession(c.Request.Context(), cur(c).ID, req.LineID); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type runStartReq struct {
	LineID      int64  `json:"line_id"`
	PlanItemID  int64  `json:"plan_item_id"`
	PlanVersion *int   `json:"plan_version"`
	Resolution  string `json:"resolution"` // to'xtagan (nosozlik) holatdan model boshlanganda: nosozlik qanday bartaraf etildi
}

func (s *Server) opRunStart(c *gin.Context) {
	var req runStartReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 || req.PlanItemID <= 0 {
		badRequest(c, "Liniya va modelni ko'rsating")
		return
	}
	ver := -1
	if req.PlanVersion != nil {
		ver = *req.PlanVersion
	}
	if err := s.Op.StartRun(c.Request.Context(), cur(c).ID, req.LineID, req.PlanItemID, ver, req.Resolution); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type reasonBody struct {
	LineID     int64  `json:"line_id"`
	ReasonID   int64  `json:"reason_id"`
	Note       string `json:"note"`
	FaultID    int64  `json:"fault_id"`   // tanlangan nosozlik turi
	FaultName  string `json:"fault_name"` // yoki yangi nosozlik nomi
	Resolution string `json:"resolution"` // oldingi nosozlik qanday bartaraf etilgani (sabab almashtirilganda)
}

func (r reasonBody) fault() opflow.FaultInput {
	return opflow.FaultInput{ID: r.FaultID, Name: r.FaultName}
}

func bindReason(c *gin.Context) (reasonBody, bool) {
	var req reasonBody
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 || req.ReasonID <= 0 {
		badRequest(c, "Liniya va sababni ko'rsating")
		return req, false
	}
	return req, true
}

func (s *Server) opRunFinish(c *gin.Context) {
	req, ok := bindReason(c)
	if !ok {
		return
	}
	if err := s.Op.FinishRun(c.Request.Context(), cur(c).ID, req.LineID, req.ReasonID, req.Note, req.fault()); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) opDowntimeStart(c *gin.Context) {
	req, ok := bindReason(c)
	if !ok {
		return
	}
	if err := s.Op.StartDowntime(c.Request.Context(), cur(c).ID, req.LineID, req.ReasonID, req.Note, req.fault()); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) opDowntimeReason(c *gin.Context) {
	req, ok := bindReason(c)
	if !ok {
		return
	}
	if err := s.Op.ChangeDowntimeReason(c.Request.Context(), cur(c).ID, req.LineID, req.ReasonID, req.Note, req.fault(), req.Resolution); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) opDowntimeResume(c *gin.Context) {
	var req struct {
		LineID     int64  `json:"line_id"`
		Resolution string `json:"resolution"` // nosozlik qanday bartaraf etildi (uskuna to'xtalishi uchun majburiy)
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "Liniyani ko'rsating")
		return
	}
	if err := s.Op.Resume(c.Request.Context(), cur(c).ID, req.LineID, req.Resolution); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type printReq struct {
	LineID      int64 `json:"line_id"`
	BindingID   int64 `json:"binding_id"`
	Copies      int   `json:"copies"`
	PlanVersion *int  `json:"plan_version"`
}

func (s *Server) opPrint(c *gin.Context) {
	var req printReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	ver := -1
	if req.PlanVersion != nil {
		ver = *req.PlanVersion
	}
	job, err := s.Op.StartPrint(c.Request.Context(), cur(c).ID, opflow.PrintRequest{LineID: req.LineID, BindingID: req.BindingID, Copies: req.Copies, PlanVersion: ver})
	if err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, job)
}

func (s *Server) opPrintJob(c *gin.Context) {
	job, oe := s.Op.Job(cur(c).ID, c.Param("id"))
	if oe != nil {
		s.opFail(c, oe)
		return
	}
	c.JSON(http.StatusOK, job)
}

type reprintReq struct {
	LineID    int64  `json:"line_id"`
	LabelID   int64  `json:"label_id"`
	BindingID int64  `json:"binding_id"`
	Reason    string `json:"reason"`
}

func (s *Server) opReprint(c *gin.Context) {
	var req reprintReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 || req.LabelID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if err := s.Op.Reprint(c.Request.Context(), cur(c).ID, req.LineID, req.LabelID, req.BindingID, req.Reason); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---- mobil sozlamalar paroli (REJA.md 5.6) ----

// mobileSettings kirishdan oldin: parol .env dagi MOBILE_SETTINGS_PASSWORD bilan serverda tekshiriladi;
// to'g'ri bo'lsa faol liniyalar ro'yxati qaytadi.
func (s *Server) mobileSettings(c *gin.Context) {
	if s.Cfg.MobileSettingsPassword == "" {
		fail(c, http.StatusServiceUnavailable, "Sozlamalar paroli serverda belgilanmagan")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "Parolni kiriting")
		return
	}
	key := "mobile-settings|" + c.ClientIP()
	if remaining, blocked := s.limiter.blocked(key); blocked {
		fail(c, http.StatusTooManyRequests, "Juda ko'p noto'g'ri urinish. "+strconv.Itoa(int(remaining.Seconds()))+" soniyadan keyin urinib ko'ring")
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Password), []byte(s.Cfg.MobileSettingsPassword)) != 1 {
		s.limiter.fail(key)
		s.Log.Warn().Str("ip", c.ClientIP()).Msg("mobil sozlamalar: noto'g'ri parol")
		fail(c, http.StatusUnauthorized, "Parol noto'g'ri")
		return
	}
	s.limiter.reset(key)
	s.metaLines(c)
}

// ---- idempotentlik (takror bosishdan himoya) ----

type captureWriter struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

func (w *captureWriter) Write(b []byte) (int, error) {
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

// idempotent "Idempotency-Key" sarlavhasi bilan kelgan so'rovni bir marta bajaradi: takror kelsa, birinchi
// javob qaytariladi. Muvaffaqiyatsiz (2xx emas) javob saqlanmaydi, shuning uchun qayta urinish mumkin.
func (s *Server) idempotent() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Idempotency-Key")
		if raw == "" {
			c.Next()
			return
		}
		if len(raw) > 100 {
			badRequest(c, "Idempotency-Key juda uzun")
			return
		}
		u := cur(c)
		key := strconv.FormatInt(u.ID, 10) + ":" + c.FullPath() + ":" + raw
		ctx := c.Request.Context()
		tag, err := s.DB.Exec(ctx, `INSERT INTO idempotency_keys (key, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, key, u.ID)
		if err != nil {
			s.internal(c, err)
			return
		}
		if tag.RowsAffected() == 0 {
			var resp []byte
			err := s.DB.QueryRow(ctx, `SELECT response FROM idempotency_keys WHERE key = $1`, key).Scan(&resp)
			if err != nil && err != pgx.ErrNoRows {
				s.internal(c, err)
				return
			}
			if len(resp) == 0 {
				fail(c, http.StatusConflict, "Bu so'rov hozir bajarilmoqda")
				return
			}
			var saved struct {
				Status int             `json:"status"`
				Body   json.RawMessage `json:"body"`
			}
			if json.Unmarshal(resp, &saved) != nil {
				s.internal(c, errors.New("idempotency javobi buzilgan"))
				return
			}
			c.Header("Idempotent-Replay", "true")
			c.Data(saved.Status, "application/json; charset=utf-8", saved.Body)
			c.Abort()
			return
		}
		w := &captureWriter{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()
		status := c.Writer.Status()
		bg := context.Background()
		if status >= 200 && status < 300 {
			b, _ := json.Marshal(gin.H{"status": status, "body": json.RawMessage(bytes.TrimSpace(w.buf.Bytes()))})
			_, _ = s.DB.Exec(bg, `UPDATE idempotency_keys SET response = $2::jsonb WHERE key = $1`, key, string(b))
		} else {
			_, _ = s.DB.Exec(bg, `DELETE FROM idempotency_keys WHERE key = $1`, key)
		}
	}
}
