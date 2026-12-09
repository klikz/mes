package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"mes/internal/auth"
)

const tvPrefix = "tv_"

// tvAllowedPaths TV kaliti kira oladigan yagona (faqat GET) yo'llar: jonli panel va tashkilot nomi.
var tvAllowedPaths = map[string]bool{
	"/api/dashboard":           true,
	"/api/dashboard/lines/:id": true,
	"/api/live":                true,
	"/api/meta/config":         true,
}

func hashTV(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// authTV TV kalitini tekshiradi: bekor qilinmagan bo'lishi va faqat ruxsat etilgan GET yo'llariga kirishi shart.
func (s *Server) authTV(c *gin.Context, raw string) {
	var id int64
	var name string
	err := s.DB.QueryRow(c.Request.Context(),
		`SELECT id, name FROM tv_tokens WHERE token_hash = $1 AND revoked_at IS NULL`, hashTV(raw)).Scan(&id, &name)
	if err != nil {
		fail(c, http.StatusUnauthorized, "TV kaliti yaroqsiz yoki bekor qilingan")
		return
	}
	if c.Request.Method != http.MethodGet || !tvAllowedPaths[c.FullPath()] {
		fail(c, http.StatusForbidden, "TV kaliti faqat jonli panelni ko'rish uchun")
		return
	}
	// oxirgi foydalanish vaqti: daqiqada ko'pi bilan bir marta yoziladi
	_, _ = s.DB.Exec(c.Request.Context(), `UPDATE tv_tokens SET last_used_at = now() WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, id)
	c.Set(userKey, &CurrentUser{ID: 0, Login: "tv", Display: "TV: " + name, TV: true, Perms: auth.Perms{"dashboard": viewLevel}})
	c.Next()
}

type tvTokenDTO struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	CreatedBy  string     `json:"created_by"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

func (s *Server) tvTokensList(c *gin.Context) {
	rows, err := s.DB.Query(c.Request.Context(), `
		SELECT t.id, t.name, t.created_at, COALESCE(u.login, ''), t.last_used_at, t.revoked_at
		FROM tv_tokens t LEFT JOIN users u ON u.id = t.created_by ORDER BY t.revoked_at IS NOT NULL, t.id DESC`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []tvTokenDTO{}
	for rows.Next() {
		var d tvTokenDTO
		if err := rows.Scan(&d.ID, &d.Name, &d.CreatedAt, &d.CreatedBy, &d.LastUsedAt, &d.RevokedAt); err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, d)
	}
	c.JSON(http.StatusOK, out)
}

// tvTokenCreate yangi kalit yaratadi. Kalitning o'zi faqat shu javobda ko'rsatiladi (bazada faqat hash saqlanadi).
func (s *Server) tvTokenCreate(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || trim(req.Name) == "" || len(trim(req.Name)) > 80 {
		badRequest(c, "Kalit uchun nom kiriting (masalan, \"Sex TV\")")
		return
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		s.internal(c, err)
		return
	}
	token := tvPrefix + base64.RawURLEncoding.EncodeToString(buf)
	var id int64
	var created time.Time
	err := s.DB.QueryRow(c.Request.Context(),
		`INSERT INTO tv_tokens (name, token_hash, created_by) VALUES ($1, $2, $3) RETURNING id, created_at`,
		trim(req.Name), hashTV(token), cur(c).ID).Scan(&id, &created)
	if err != nil {
		s.internal(c, err)
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "tv_token.create", "tv_token", itoa(id), nil, gin.H{"name": trim(req.Name)})
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": trim(req.Name), "token": token, "created_at": created})
}

func (s *Server) tvTokenRevoke(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(), `UPDATE tv_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Kalit topilmadi yoki allaqachon bekor qilingan")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "tv_token.revoke", "tv_token", itoa(id), nil, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
