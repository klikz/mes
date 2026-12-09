package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"mes/internal/auth"
)

const userKey = "current_user"

type CurrentUser struct {
	ID      int64
	Login   string
	Display string
	IsSuper bool
	Perms   auth.Perms
	TV      bool // TV kaliti: faqat jonli panelni o'qish mumkin
}

func (u *CurrentUser) Can(key, level string) bool {
	return u.IsSuper || u.Perms.Has(key, level)
}

func cur(c *gin.Context) *CurrentUser {
	v, _ := c.Get(userKey)
	u, _ := v.(*CurrentUser)
	return u
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func displayName(first, last, login string) string {
	name := strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
	if name == "" {
		return login
	}
	return name
}

func (s *Server) loadPerms(ctx context.Context, userID int64) (auth.Perms, error) {
	rows, err := s.DB.Query(ctx, `SELECT permission_key, level FROM user_permissions WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p := auth.Perms{}
	for rows.Next() {
		var k, l string
		if err := rows.Scan(&k, &l); err != nil {
			return nil, err
		}
		p[k] = l
	}
	return p, rows.Err()
}

func (s *Server) authRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			fail(c, http.StatusUnauthorized, "Tizimga kiring")
			return
		}
		if raw := strings.TrimPrefix(header, "Bearer "); strings.HasPrefix(raw, tvPrefix) {
			s.authTV(c, raw)
			return
		}
		claims, err := auth.ParseToken(s.Cfg.JWTSecret, strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			fail(c, http.StatusUnauthorized, "Sessiya tugagan, qayta kiring")
			return
		}
		var (
			login, first, last string
			active, super      bool
			tv                 int
		)
		err = s.DB.QueryRow(c.Request.Context(),
			`SELECT login, first_name, last_name, is_active, is_superadmin, token_version FROM users WHERE id = $1`,
			claims.UserID).Scan(&login, &first, &last, &active, &super, &tv)
		if err != nil || !active || tv != claims.TokenVersion {
			fail(c, http.StatusUnauthorized, "Sessiya tugagan, qayta kiring")
			return
		}
		perms := auth.Perms{}
		if !super {
			if perms, err = s.loadPerms(c.Request.Context(), claims.UserID); err != nil {
				s.internal(c, err)
				return
			}
		}
		c.Set(userKey, &CurrentUser{ID: claims.UserID, Login: login, Display: displayName(first, last, login), IsSuper: super, Perms: perms})
		c.Next()
	}
}

func (s *Server) requirePerm(key, level string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := cur(c)
		if u == nil || !u.Can(key, level) {
			fail(c, http.StatusForbidden, "Ruxsat yo'q")
			return
		}
		c.Next()
	}
}

// ---- kirishdagi noto'g'ri urinishlarni cheklash ----

type attempt struct {
	fails int
	until time.Time
}

type loginLimiter struct {
	mu sync.Mutex
	m  map[string]*attempt
}

const (
	maxFails    = 5
	lockoutTime = 5 * time.Minute
)

func newLoginLimiter() *loginLimiter { return &loginLimiter{m: map[string]*attempt{}} }

func (l *loginLimiter) blocked(key string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[key]
	if a == nil {
		return 0, false
	}
	if remaining := time.Until(a.until); remaining > 0 {
		return remaining, true
	}
	return 0, false
}

func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.m[key]
	if a == nil {
		a = &attempt{}
		l.m[key] = a
	}
	if !a.until.IsZero() && time.Now().After(a.until) {
		a.fails = 0
		a.until = time.Time{}
	}
	a.fails++
	if a.fails >= maxFails {
		a.until = time.Now().Add(lockoutTime)
		a.fails = 0
	}
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, key)
}
