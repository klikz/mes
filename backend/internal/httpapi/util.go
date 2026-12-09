package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	viewLevel   = "view"
	manageLevel = "manage"
)

func fail(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func (s *Server) internal(c *gin.Context, err error) {
	s.Log.Error().Err(err).Str("path", c.Request.URL.Path).Msg("ichki xato")
	fail(c, http.StatusInternalServerError, "Ichki xato yuz berdi")
}

func badRequest(c *gin.Context, msg string) { fail(c, http.StatusBadRequest, msg) }

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func isUnique(err error) bool { return pgCode(err) == "23505" }
func isFK(err error) bool     { return pgCode(err) == "23503" }

func pathID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		badRequest(c, "Identifikator noto'g'ri")
		return 0, false
	}
	return id, true
}

func (s *Server) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// audit o'zgarishni audit_log ga yozadi (xato bo'lsa asosiy amalni to'xtatmaydi).
func (s *Server) audit(ctx context.Context, db execer, userID int64, action, entity, entityID string, oldV, newV any) {
	toJSON := func(v any) any {
		if v == nil {
			return nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		return string(b)
	}
	_, err := db.Exec(ctx,
		`INSERT INTO audit_log (user_id, action, entity, entity_id, old_value, new_value)
		 VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb)`,
		userID, action, entity, entityID, toJSON(oldV), toJSON(newV))
	if err != nil {
		s.Log.Warn().Err(err).Str("action", action).Msg("audit yozilmadi")
	}
}

func trim(s string) string { return strings.TrimSpace(s) }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// pgxTx tranzaksiya va uning kontekstini birga uzatish uchun.
type pgxTx struct {
	ctx context.Context
	tx  pgx.Tx
}
