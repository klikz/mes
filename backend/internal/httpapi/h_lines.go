package httpapi

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var lineCodeRe = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

type lineDTO struct {
	ID                 int64      `json:"id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	IsActive           bool       `json:"is_active"`
	IsArchived         bool       `json:"is_archived"`
	SortOrder          int        `json:"sort_order"`
	Note               string     `json:"note"`
	MinDowntimeSeconds int        `json:"min_downtime_seconds"`
	ArchivedAt         *time.Time `json:"archived_at"`
}

const lineCols = `id, code, name, is_active, is_archived, sort_order, note, min_downtime_seconds, archived_at`

func scanLine(row pgx.Row) (lineDTO, error) {
	var l lineDTO
	err := row.Scan(&l.ID, &l.Code, &l.Name, &l.IsActive, &l.IsArchived, &l.SortOrder, &l.Note, &l.MinDowntimeSeconds, &l.ArchivedAt)
	return l, err
}

func (s *Server) linesList(c *gin.Context) {
	where := "WHERE NOT is_archived"
	if c.Query("include_archived") == "1" {
		where = ""
	}
	rows, err := s.DB.Query(c.Request.Context(), `SELECT `+lineCols+` FROM lines `+where+` ORDER BY is_archived, sort_order, lower(code)`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []lineDTO{}
	for rows.Next() {
		l, err := scanLine(rows)
		if err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, l)
	}
	c.JSON(http.StatusOK, out)
}

type lineReq struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	IsActive           *bool  `json:"is_active"`
	SortOrder          int    `json:"sort_order"`
	Note               string `json:"note"`
	MinDowntimeSeconds int    `json:"min_downtime_seconds"`
}

func validateLineReq(req *lineReq) string {
	req.Code = trim(req.Code)
	req.Name = trim(req.Name)
	if len(req.Code) == 0 || len(req.Code) > 32 || !lineCodeRe.MatchString(req.Code) {
		return "Liniya kodi faqat lotin harf, raqam va tire bo'lishi kerak (32 belgigacha)"
	}
	if req.Name == "" {
		return "Liniya nomini kiriting"
	}
	if req.MinDowntimeSeconds < 0 {
		return "Eng qisqa to'xtalish manfiy bo'lishi mumkin emas"
	}
	return ""
}

func (s *Server) lineCreate(c *gin.Context) {
	var req lineReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateLineReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	ctx := c.Request.Context()
	var line lineDTO
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		line, err = scanLine(tx.QueryRow(ctx,
			`INSERT INTO lines (code, name, is_active, sort_order, note, min_downtime_seconds)
			 VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+lineCols,
			req.Code, req.Name, active, req.SortOrder, trim(req.Note), req.MinDowntimeSeconds))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO line_status (line_id) VALUES ($1)`, line.ID); err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "line.create", "line", itoa(line.ID), nil, line)
		return nil
	})
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bu liniya kodi band")
			return
		}
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, line)
}

// lineBusy ochiq seans, ochiq to'xtalish yoki faol run borligini tekshiradi.
func (s *Server) lineBusy(ctx context.Context, db pgx.Tx, lineID int64) (bool, error) {
	var busy bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM line_sessions WHERE line_id = $1 AND ended_at IS NULL)
		    OR EXISTS (SELECT 1 FROM downtimes     WHERE line_id = $1 AND ended_at IS NULL)
		    OR EXISTS (SELECT 1 FROM runs          WHERE line_id = $1 AND status = 'running')`, lineID).Scan(&busy)
	return busy, err
}

func (s *Server) lineUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req lineReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateLineReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	ctx := c.Request.Context()
	var line lineDTO
	var notFound, busy bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		old, err := scanLine(tx.QueryRow(ctx, `SELECT `+lineCols+` FROM lines WHERE id = $1 FOR UPDATE`, id))
		if err == pgx.ErrNoRows {
			notFound = true
			return nil
		}
		if err != nil {
			return err
		}
		active := old.IsActive
		if req.IsActive != nil {
			active = *req.IsActive
		}
		if old.IsActive && !active {
			if busy, err = s.lineBusy(ctx, tx, id); err != nil || busy {
				return err
			}
		}
		if old.IsArchived {
			active = false
		}
		line, err = scanLine(tx.QueryRow(ctx,
			`UPDATE lines SET code = $2, name = $3, is_active = $4, sort_order = $5, note = $6,
			        min_downtime_seconds = $7, updated_at = now()
			 WHERE id = $1 RETURNING `+lineCols,
			id, req.Code, req.Name, active, req.SortOrder, trim(req.Note), req.MinDowntimeSeconds))
		if err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "line.update", "line", itoa(id), old, line)
		return nil
	})
	switch {
	case err != nil && isUnique(err):
		fail(c, http.StatusConflict, "Bu liniya kodi band")
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Liniya topilmadi")
	case busy:
		fail(c, http.StatusConflict, "Liniyada ochiq seans yoki to'xtalish bor: avval ishni yakunlang")
	default:
		c.JSON(http.StatusOK, line)
	}
}

func (s *Server) lineArchive(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var notFound, busy bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		old, err := scanLine(tx.QueryRow(ctx, `SELECT `+lineCols+` FROM lines WHERE id = $1 FOR UPDATE`, id))
		if err == pgx.ErrNoRows {
			notFound = true
			return nil
		}
		if err != nil {
			return err
		}
		if old.IsArchived {
			return nil
		}
		if busy, err = s.lineBusy(ctx, tx, id); err != nil || busy {
			return err
		}
		// kod UUID bilan bo'shatiladi (tiklash yo'q)
		suffix := "-" + uuid.NewString()
		if _, err := tx.Exec(ctx,
			`UPDATE lines SET is_archived = TRUE, is_active = FALSE, archived_at = now(), code = code || $2, updated_at = now() WHERE id = $1`,
			id, suffix); err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "line.archive", "line", itoa(id), old, nil)
		return nil
	})
	switch {
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Liniya topilmadi")
	case busy:
		fail(c, http.StatusConflict, "Liniyada ochiq seans yoki to'xtalish bor: avval ishni yakunlang")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
