package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg" // PNG/JPEG dekodlash uchun
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"mes/internal/auth"
	"mes/internal/faceclient"
)

const faceMaxUpload = 10 << 20 // 10 MB

type faceDTO struct {
	ID        int64           `json:"id"`
	CreatedAt time.Time       `json:"created_at"`
	Quality   json.RawMessage `json:"quality"`
}

func (s *Server) faceDir() string {
	if s.Cfg.FaceDir != "" {
		return s.Cfg.FaceDir
	}
	return "data/faces"
}

// readFaceImage yuklangan rasmni o'qib, formatini tekshiradi (JPEG/PNG, <= 10 MB).
func readFaceImage(c *gin.Context) ([]byte, string, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, faceMaxUpload)
	fh, err := c.FormFile("file")
	if err != nil {
		badRequest(c, "Yuz rasmini tanlang (JPEG/PNG, 10 MB gacha)")
		return nil, "", false
	}
	f, err := fh.Open()
	if err != nil {
		badRequest(c, "Faylni o'qib bo'lmadi")
		return nil, "", false
	}
	defer f.Close()
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(f); err != nil {
		badRequest(c, "Faylni o'qib bo'lmadi")
		return nil, "", false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil || (format != "jpeg" && format != "png") {
		badRequest(c, "Faqat JPEG yoki PNG rasm qabul qilinadi")
		return nil, "", false
	}
	if cfg.Width > 6000 || cfg.Height > 6000 {
		badRequest(c, "Rasm o'lchami juda katta")
		return nil, "", false
	}
	ext := ".jpg"
	if format == "png" {
		ext = ".png"
	}
	return buf.Bytes(), ext, true
}

func qualityReasons(q faceclient.Quality) string {
	if len(q.Reasons) > 0 {
		return strings.Join(q.Reasons, "; ")
	}
	if !q.Detected {
		return "Yuz topilmadi — kameraga qarab turing"
	}
	return "Yuz sifati yetarli emas"
}

// ---- admin: foydalanuvchi yuz rasmlari (1-5 ta) ----

func (s *Server) userFacesList(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || uid <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	rows, err := s.DB.Query(c.Request.Context(),
		`SELECT id, created_at, quality FROM user_faces WHERE user_id = $1 ORDER BY id`, uid)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	faces := []faceDTO{}
	for rows.Next() {
		var f faceDTO
		if err := rows.Scan(&f.ID, &f.CreatedAt, &f.Quality); err != nil {
			s.internal(c, err)
			return
		}
		faces = append(faces, f)
	}
	c.JSON(http.StatusOK, gin.H{"faces": faces, "max": s.Cfg.FaceMaxImages})
}

// userFaceCreate yangi yuz rasmini qabul qiladi: sifat + anti-spoof tekshiruvidan o'tishi shart.
func (s *Server) userFaceCreate(c *gin.Context) {
	uid, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || uid <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	var exists bool
	if err := s.DB.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, uid).Scan(&exists); err != nil {
		s.internal(c, err)
		return
	}
	if !exists {
		fail(c, http.StatusNotFound, "Foydalanuvchi topilmadi")
		return
	}
	var n int
	if err := s.DB.QueryRow(c.Request.Context(), `SELECT COUNT(*) FROM user_faces WHERE user_id = $1`, uid).Scan(&n); err != nil {
		s.internal(c, err)
		return
	}
	if n >= s.Cfg.FaceMaxImages {
		fail(c, http.StatusBadRequest, fmt.Sprintf("Bu foydalanuvchi uchun maksimal %d ta rasm saqlanadi", s.Cfg.FaceMaxImages))
		return
	}
	img, ext, ok := readFaceImage(c)
	if !ok {
		return
	}
	// Ro'yxatdan o'tkazish: etalon rasm oddiy fotosurat bo'lishi mumkin, shuning uchun anti-spoofing talab qilinmaydi.
	res, err := s.Face.Analyze(c.Request.Context(), img, nil, "enroll")
	if err != nil {
		fail(c, http.StatusBadGateway, "Yuz servisi javob bermayapti: "+err.Error())
		return
	}
	if !res.Quality.Detected || !res.Quality.Pass {
		fail(c, http.StatusUnprocessableEntity, qualityReasons(res.Quality))
		return
	}
	if len(res.Embedding) == 0 {
		fail(c, http.StatusBadGateway, "Yuz servisi embeding qaytarmadi")
		return
	}
	if err := os.MkdirAll(s.faceDir(), 0o755); err != nil {
		s.internal(c, err)
		return
	}
	name := uuid.NewString() + ext
	if err := os.WriteFile(filepath.Join(s.faceDir(), name), img, 0o644); err != nil {
		s.internal(c, err)
		return
	}
	qb, _ := json.Marshal(res.Quality)
	var id int64
	err = s.DB.QueryRow(c.Request.Context(),
		`INSERT INTO user_faces (user_id, image_path, embedding, quality) VALUES ($1, $2, $3, $4::jsonb) RETURNING id`,
		uid, name, res.Embedding, string(qb)).Scan(&id)
	if err != nil {
		_ = os.Remove(filepath.Join(s.faceDir(), name))
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "quality": json.RawMessage(qb)})
}

func (s *Server) userFaceDelete(c *gin.Context) {
	fid, err := strconv.ParseInt(c.Param("faceId"), 10, 64)
	if err != nil || fid <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	var path string
	err = s.DB.QueryRow(c.Request.Context(), `SELECT image_path FROM user_faces WHERE id = $1`, fid).Scan(&path)
	if err == pgx.ErrNoRows {
		fail(c, http.StatusNotFound, "Rasm topilmadi")
		return
	}
	if err != nil {
		s.internal(c, err)
		return
	}
	if _, err := s.DB.Exec(c.Request.Context(), `DELETE FROM user_faces WHERE id = $1`, fid); err != nil {
		s.internal(c, err)
		return
	}
	if p := filepath.Join(s.faceDir(), path); strings.HasPrefix(p, s.faceDir()) {
		_ = os.Remove(p)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---- mobil: yuz bilan avtorizatsiya va liniya qabul qilish ----

// identifyByFace rasmni tahlil qilib, barcha faol foydalanuvchilar yuzlari ichidan eng mosini topadi.
func (s *Server) identifyByFace(c *gin.Context, limitKey string) (int64, bool) {
	img, _, ok := readFaceImage(c)
	if !ok {
		return 0, false
	}
	if remaining, blocked := s.limiter.blocked(limitKey); blocked {
		fail(c, http.StatusTooManyRequests, "Juda ko'p urinish. "+remaining.Round(time.Second).String()+" dan keyin urinib ko'ring")
		return 0, false
	}
	rows, err := s.DB.Query(c.Request.Context(),
		`SELECT uf.user_id, uf.embedding FROM user_faces uf JOIN users u ON u.id = uf.user_id WHERE u.is_active ORDER BY uf.user_id, uf.id`)
	if err != nil {
		s.internal(c, err)
		return 0, false
	}
	defer rows.Close()
	candidates := []faceclient.Candidate{}
	for rows.Next() {
		var uid int64
		var emb []float64
		if err := rows.Scan(&uid, &emb); err != nil {
			s.internal(c, err)
			return 0, false
		}
		candidates = append(candidates, faceclient.Candidate{ID: strconv.FormatInt(uid, 10), Embedding: emb})
	}
	if len(candidates) == 0 {
		fail(c, http.StatusUnauthorized, "Tizimda ro'yxatdan o'tgan yuzlar yo'q. Admin bilan bog'laning.")
		return 0, false
	}
	res, err := s.Face.Analyze(c.Request.Context(), img, candidates, "verify")
	if err != nil {
		s.limiter.fail(limitKey)
		fail(c, http.StatusBadGateway, "Yuz servisi mavjud emas yoki javob bermayapti. Parol bilan kiring.")
		return 0, false
	}
	if !res.Quality.Detected || !res.Quality.Pass {
		s.limiter.fail(limitKey)
		fail(c, http.StatusUnprocessableEntity, qualityReasons(res.Quality))
		return 0, false
	}
	if res.Match == nil || res.Match.Score < s.Cfg.FaceMatchThreshold {
		s.limiter.fail(limitKey)
		fail(c, http.StatusUnauthorized, "Yuz tanilmadi. Qayta urinib ko'ring yoki parolni kiriting.")
		return 0, false
	}
	uid, err := strconv.ParseInt(res.Match.ID, 10, 64)
	if err != nil || uid <= 0 {
		s.internal(c, fmt.Errorf("yuz servisi noto'g'ri ID qaytardi: %v", res.Match.ID))
		return 0, false
	}
	s.limiter.reset(limitKey)
	return uid, true
}

// faceUser yuz orqali aniqlangan foydalanuvchini tekshiradi (faol, mobil huquqi bor).
func (s *Server) faceUser(c *gin.Context, uid int64) (*userCreds, bool) {
	var u userCreds
	var active bool
	err := s.DB.QueryRow(c.Request.Context(),
		`SELECT id, login, first_name, last_name, is_active, is_superadmin, token_version FROM users WHERE id = $1`, uid).
		Scan(&u.ID, &u.Login, &u.First, &u.Last, &active, &u.Super, &u.TokenVersion)
	if err == pgx.ErrNoRows {
		fail(c, http.StatusUnauthorized, "Foydalanuvchi topilmadi")
		return nil, false
	}
	if err != nil {
		s.internal(c, err)
		return nil, false
	}
	if !active {
		fail(c, http.StatusForbidden, "Hisobingiz bloklangan")
		return nil, false
	}
	if !u.Super {
		perms, err := s.loadPerms(c.Request.Context(), u.ID)
		if err != nil {
			s.internal(c, err)
			return nil, false
		}
		if !perms.Has("mobile", viewLevel) {
			fail(c, http.StatusForbidden, "Mobil ilovaga kirish huquqi yo'q")
			return nil, false
		}
		u.Perms = perms
	}
	return &u, true
}

// faceLogin mobil ilova uchun: yuz rasmi orqali 1:N identifikatsiya va token.
func (s *Server) faceLogin(c *gin.Context) {
	uid, ok := s.identifyByFace(c, "face|"+c.ClientIP())
	if !ok {
		return
	}
	u, ok := s.faceUser(c, uid)
	if !ok {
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

// handoverAcceptFace liniya qabul qilish: yuz orqali identifikatsiya + Op.Accept.
func (s *Server) handoverAcceptFace(c *gin.Context) {
	lineID, err := strconv.ParseInt(c.PostForm("line_id"), 10, 64)
	if err != nil || lineID <= 0 {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	uid, ok := s.identifyByFace(c, "acceptface|"+c.ClientIP())
	if !ok {
		return
	}
	u, ok := s.faceUser(c, uid)
	if !ok {
		return
	}
	if err := s.Op.Accept(c.Request.Context(), uid, lineID); err != nil {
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