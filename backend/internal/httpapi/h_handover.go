package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/auth"
	"mes/internal/opflow"
)

type handoverStartReq struct {
	LineID          int64  `json:"line_id"`
	EquipmentStatus string `json:"equipment_status"`
	ProblemNote     string `json:"problem_note"`
	Note            string `json:"note"`
}

func (s *Server) opHandoverStart(c *gin.Context) {
	var req handoverStartReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if req.EquipmentStatus == "" {
		req.EquipmentStatus = "ok"
	}
	err := s.Op.StartHandover(c.Request.Context(), cur(c).ID, opflow.HandoverStart{
		LineID: req.LineID, Equipment: req.EquipmentStatus, ProblemNote: req.ProblemNote, Note: req.Note,
	})
	if err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) opHandoverCancel(c *gin.Context) {
	var req lineOnly
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "Liniyani ko'rsating")
		return
	}
	if err := s.Op.CancelHandover(c.Request.Context(), cur(c).ID, req.LineID, false, ""); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type equipmentReq struct {
	LineID          int64  `json:"line_id"`
	EquipmentStatus string `json:"equipment_status"`
	Note            string `json:"note"`
}

func (s *Server) opHandoverEquipment(c *gin.Context) {
	var req equipmentReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if err := s.Op.SetEquipment(c.Request.Context(), cur(c).ID, req.LineID, req.EquipmentStatus, req.Note, false); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---- ommaviy (tokensiz) endpointlar: qabul qilish dialogi 5.7 ----

// mobileLineState telefon (liniyaga biriktirilgan) ekrani uchun: holat va qabul qilish dialogi ma'lumoti.
func (s *Server) mobileLineState(c *gin.Context) {
	lineID, ok := queryInt(c, "line_id")
	if !ok {
		return
	}
	out, err := s.Op.PublicState(c.Request.Context(), lineID)
	if err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

type acceptReq struct {
	LineID   int64  `json:"line_id"`
	Login    string `json:"login"`
	Password string `json:"password"`
	Note     string `json:"note"`
}

// credentialUser login/parolni tekshiradi (noto'g'ri urinishlar cheklanadi) va mobil huquqini talab qiladi.
func (s *Server) credentialUser(c *gin.Context, login, password string) (int64, *userCreds, bool) {
	login = trim(login)
	if login == "" || password == "" {
		badRequest(c, "Login va parolni kiriting")
		return 0, nil, false
	}
	key := "accept|" + strings.ToLower(login) + "|" + c.ClientIP()
	if remaining, blocked := s.limiter.blocked(key); blocked {
		fail(c, http.StatusTooManyRequests, "Juda ko'p noto'g'ri urinish. "+remaining.Round(time.Second).String()+" dan keyin urinib ko'ring")
		return 0, nil, false
	}
	var u userCreds
	var hash string
	var active bool
	err := s.DB.QueryRow(c.Request.Context(),
		`SELECT id, password_hash, first_name, last_name, is_active, is_superadmin, token_version FROM users WHERE lower(login) = lower($1)`, login).
		Scan(&u.ID, &hash, &u.First, &u.Last, &active, &u.Super, &u.TokenVersion)
	if err == pgx.ErrNoRows || (err == nil && !auth.CheckPassword(hash, password)) {
		s.limiter.fail(key)
		fail(c, http.StatusUnauthorized, "Login yoki parol noto'g'ri")
		return 0, nil, false
	}
	if err != nil {
		s.internal(c, err)
		return 0, nil, false
	}
	if !active {
		fail(c, http.StatusForbidden, "Hisobingiz bloklangan")
		return 0, nil, false
	}
	u.Login = login
	if !u.Super {
		perms, err := s.loadPerms(c.Request.Context(), u.ID)
		if err != nil {
			s.internal(c, err)
			return 0, nil, false
		}
		if !perms.Has("mobile", viewLevel) {
			fail(c, http.StatusForbidden, "Mobil ilovaga kirish huquqi yo'q")
			return 0, nil, false
		}
		u.Perms = perms
	}
	s.limiter.reset(key)
	return u.ID, &u, true
}

type userCreds struct {
	ID           int64
	Login        string
	First, Last  string
	Super        bool
	TokenVersion int
	Perms        auth.Perms
}

// handoverAccept qabul qiluvchi login/parol bilan liniyani qabul qiladi (topshirish yoki smena almashinuvi).
// Muvaffaqiyatli bo'lsa, shu operator uchun token qaytariladi (ilova darhol ishlay boshlaydi).
func (s *Server) handoverAccept(c *gin.Context) {
	var req acceptReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	uid, u, ok := s.credentialUser(c, req.Login, req.Password)
	if !ok {
		return
	}
	if err := s.Op.Accept(c.Request.Context(), uid, req.LineID); err != nil {
		s.opFail(c, err)
		return
	}
	token, err := auth.NewToken(s.Cfg.JWTSecret, uid, u.TokenVersion, tokenTTL)
	if err != nil {
		s.internal(c, err)
		return
	}
	_, _ = s.DB.Exec(c.Request.Context(), `UPDATE users SET last_login_at = now() WHERE id = $1`, uid)
	user := &CurrentUser{ID: uid, Login: u.Login, Display: displayName(u.First, u.Last, u.Login), IsSuper: u.Super, Perms: u.Perms}
	me, _ := s.buildMe(c.Request.Context(), user)
	c.JSON(http.StatusOK, gin.H{"token": token, "user": me})
}

// handoverReject qabul qiluvchi topshirishni izoh bilan rad etadi.
func (s *Server) handoverReject(c *gin.Context) {
	var req acceptReq
	if err := c.ShouldBindJSON(&req); err != nil || req.LineID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	uid, _, ok := s.credentialUser(c, req.Login, req.Password)
	if !ok {
		return
	}
	if err := s.Op.RejectHandover(c.Request.Context(), uid, req.LineID, req.Note); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---- rahbar (handover.force) ----

type forceReq struct {
	Note            string `json:"note"`
	EquipmentStatus string `json:"equipment_status"`
}

func (s *Server) supForceClose(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req forceReq
	_ = c.ShouldBindJSON(&req)
	if err := s.Op.ForceClose(c.Request.Context(), cur(c).ID, id, trim(req.Note)); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) supHandoverCancel(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req forceReq
	_ = c.ShouldBindJSON(&req)
	if err := s.Op.CancelHandover(c.Request.Context(), cur(c).ID, id, true, trim(req.Note)); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) supHandoverEquipment(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req forceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if err := s.Op.SetEquipment(c.Request.Context(), cur(c).ID, id, req.EquipmentStatus, req.Note, true); err != nil {
		s.opFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
