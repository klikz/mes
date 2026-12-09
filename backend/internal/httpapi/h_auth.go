package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/auth"
)

const tokenTTL = 12 * time.Hour

type loginReq struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Client   string `json:"client"` // web | mobile
}

type permDTO struct {
	Key   string `json:"key"`
	Level string `json:"level"`
}

type meDTO struct {
	ID           int64     `json:"id"`
	Login        string    `json:"login"`
	DisplayName  string    `json:"display_name"`
	IsSuperadmin bool      `json:"is_superadmin"`
	Permissions  []permDTO `json:"permissions"`
}

func (s *Server) buildMe(ctx context.Context, u *CurrentUser) (meDTO, error) {
	me := meDTO{ID: u.ID, Login: u.Login, DisplayName: u.Display, IsSuperadmin: u.IsSuper, Permissions: []permDTO{}}
	if u.IsSuper {
		for _, p := range auth.Catalog {
			me.Permissions = append(me.Permissions, permDTO{Key: p.Key, Level: manageLevel})
		}
		return me, nil
	}
	for _, p := range auth.Catalog {
		if lvl, ok := u.Perms[p.Key]; ok {
			me.Permissions = append(me.Permissions, permDTO{Key: p.Key, Level: lvl})
		}
	}
	return me, nil
}

func (s *Server) login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "Login va parolni kiriting")
		return
	}
	req.Login = trim(req.Login)
	if req.Login == "" || req.Password == "" {
		badRequest(c, "Login va parolni kiriting")
		return
	}
	limitKey := strings.ToLower(req.Login) + "|" + c.ClientIP()
	if remaining, blocked := s.limiter.blocked(limitKey); blocked {
		fail(c, http.StatusTooManyRequests, "Juda ko'p noto'g'ri urinish. "+remaining.Round(time.Second).String()+" dan keyin urinib ko'ring")
		return
	}

	var (
		id                int64
		hash, first, last string
		active, super     bool
		tv                int
	)
	err := s.DB.QueryRow(c.Request.Context(),
		`SELECT id, password_hash, first_name, last_name, is_active, is_superadmin, token_version
		 FROM users WHERE lower(login) = lower($1)`, req.Login).
		Scan(&id, &hash, &first, &last, &active, &super, &tv)
	if err != nil && err != pgx.ErrNoRows {
		s.internal(c, err)
		return
	}
	if err == pgx.ErrNoRows || !auth.CheckPassword(hash, req.Password) {
		s.limiter.fail(limitKey)
		fail(c, http.StatusUnauthorized, "Login yoki parol noto'g'ri")
		return
	}
	if !active {
		fail(c, http.StatusForbidden, "Hisobingiz bloklangan")
		return
	}

	user := &CurrentUser{ID: id, Login: req.Login, Display: displayName(first, last, req.Login), IsSuper: super}
	if !super {
		perms, err := s.loadPerms(c.Request.Context(), id)
		if err != nil {
			s.internal(c, err)
			return
		}
		user.Perms = perms
		if req.Client == "mobile" && !perms.Has("mobile", viewLevel) {
			fail(c, http.StatusForbidden, "Mobil ilovaga kirish huquqi yo'q")
			return
		}
	}
	s.limiter.reset(limitKey)

	token, err := auth.NewToken(s.Cfg.JWTSecret, id, tv, tokenTTL)
	if err != nil {
		s.internal(c, err)
		return
	}
	_, _ = s.DB.Exec(c.Request.Context(), `UPDATE users SET last_login_at = now() WHERE id = $1`, id)

	me, _ := s.buildMe(c.Request.Context(), user)
	c.JSON(http.StatusOK, gin.H{"token": token, "user": me})
}

func (s *Server) me(c *gin.Context) {
	me, _ := s.buildMe(c.Request.Context(), cur(c))
	c.JSON(http.StatusOK, me)
}
