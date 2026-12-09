package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type reasonDTO struct {
	ID              int64  `json:"id"`
	CategoryID      int64  `json:"category_id"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	CommentRequired bool   `json:"comment_required"`
	RequiresFault   bool   `json:"requires_fault"`
	IsSystem        bool   `json:"is_system"`
	IsActive        bool   `json:"is_active"`
	SortOrder       int    `json:"sort_order"`
}

type categoryDTO struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	SortOrder int         `json:"sort_order"`
	Reasons   []reasonDTO `json:"reasons"`
}

func (s *Server) downtimeCategoriesList(c *gin.Context) {
	ctx := c.Request.Context()
	crows, err := s.DB.Query(ctx, `SELECT id, name, sort_order FROM downtime_categories ORDER BY sort_order, name`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer crows.Close()
	cats := []categoryDTO{}
	idx := map[int64]int{}
	for crows.Next() {
		var cat categoryDTO
		if err := crows.Scan(&cat.ID, &cat.Name, &cat.SortOrder); err != nil {
			s.internal(c, err)
			return
		}
		cat.Reasons = []reasonDTO{}
		idx[cat.ID] = len(cats)
		cats = append(cats, cat)
	}
	rrows, err := s.DB.Query(ctx,
		`SELECT id, category_id, name, kind, comment_required, requires_fault, is_system, is_active, sort_order
		 FROM downtime_reasons ORDER BY sort_order, name`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rrows.Close()
	for rrows.Next() {
		var r reasonDTO
		if err := rrows.Scan(&r.ID, &r.CategoryID, &r.Name, &r.Kind, &r.CommentRequired, &r.RequiresFault, &r.IsSystem, &r.IsActive, &r.SortOrder); err != nil {
			s.internal(c, err)
			return
		}
		if i, ok := idx[r.CategoryID]; ok {
			cats[i].Reasons = append(cats[i].Reasons, r)
		}
	}
	c.JSON(http.StatusOK, cats)
}

type categoryReq struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

func (s *Server) downtimeCategoryCreate(c *gin.Context) {
	var req categoryReq
	if err := c.ShouldBindJSON(&req); err != nil || trim(req.Name) == "" {
		badRequest(c, "Toifa nomini kiriting")
		return
	}
	var id int64
	err := s.DB.QueryRow(c.Request.Context(),
		`INSERT INTO downtime_categories (name, sort_order) VALUES ($1, $2) RETURNING id`, trim(req.Name), req.SortOrder).Scan(&id)
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bunday toifa mavjud")
			return
		}
		s.internal(c, err)
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "downtime.category.create", "downtime_category", itoa(id), nil, req)
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": trim(req.Name), "sort_order": req.SortOrder, "reasons": []reasonDTO{}})
}

func (s *Server) downtimeCategoryUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req categoryReq
	if err := c.ShouldBindJSON(&req); err != nil || trim(req.Name) == "" {
		badRequest(c, "Toifa nomini kiriting")
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(),
		`UPDATE downtime_categories SET name = $2, sort_order = $3 WHERE id = $1`, id, trim(req.Name), req.SortOrder)
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bunday toifa mavjud")
			return
		}
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Toifa topilmadi")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "downtime.category.update", "downtime_category", itoa(id), nil, req)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) downtimeCategoryDelete(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(),
		`DELETE FROM downtime_categories c WHERE c.id = $1 AND NOT EXISTS (SELECT 1 FROM downtime_reasons r WHERE r.category_id = c.id)`, id)
	if err != nil {
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusConflict, "Toifa topilmadi yoki ichida sabablar bor")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "downtime.category.delete", "downtime_category", itoa(id), nil, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// downtimeReasonDelete sababni o'chiradi. Tizim sababi yoki to'xtalish tarixida ishlatilgan sabab o'chirilmaydi
// (tarix saqlanishi kerak): bunday sababni "Faol emas" qilish tavsiya etiladi.
func (s *Server) downtimeReasonDelete(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var system bool
	var name string
	if err := s.DB.QueryRow(ctx, `SELECT is_system, name FROM downtime_reasons WHERE id = $1`, id).Scan(&system, &name); err != nil {
		fail(c, http.StatusNotFound, "Sabab topilmadi")
		return
	}
	if system {
		fail(c, http.StatusConflict, "Tizim sababini o'chirib bo'lmaydi")
		return
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM downtime_reasons WHERE id = $1`, id); err != nil {
		if isFK(err) {
			fail(c, http.StatusConflict, "Bu sabab to'xtalishlar tarixida ishlatilgan, o'chirib bo'lmaydi. Uni \"Faol emas\" qiling")
			return
		}
		s.internal(c, err)
		return
	}
	s.audit(ctx, s.DB, cur(c).ID, "downtime.reason.delete", "downtime_reason", itoa(id), gin.H{"name": name}, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type reasonReq struct {
	CategoryID      int64  `json:"category_id"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	CommentRequired bool   `json:"comment_required"`
	RequiresFault   bool   `json:"requires_fault"`
	IsActive        *bool  `json:"is_active"`
	SortOrder       int    `json:"sort_order"`
}

func validateReasonReq(r *reasonReq) string {
	r.Name = trim(r.Name)
	if r.Name == "" {
		return "Sabab nomini kiriting"
	}
	if r.Kind != "planned" && r.Kind != "unplanned" {
		return "Turi 'planned' yoki 'unplanned' bo'lishi kerak"
	}
	if r.CategoryID <= 0 {
		return "Toifani tanlang"
	}
	return ""
}

func (s *Server) downtimeReasonCreate(c *gin.Context) {
	var req reasonReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateReasonReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	var id int64
	err := s.DB.QueryRow(c.Request.Context(),
		`INSERT INTO downtime_reasons (category_id, name, kind, comment_required, requires_fault, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		req.CategoryID, req.Name, req.Kind, req.CommentRequired, req.RequiresFault, req.SortOrder).Scan(&id)
	if err != nil {
		switch {
		case isUnique(err):
			fail(c, http.StatusConflict, "Bu toifada bunday sabab mavjud")
		case isFK(err):
			badRequest(c, "Toifa topilmadi")
		default:
			s.internal(c, err)
		}
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "downtime.reason.create", "downtime_reason", itoa(id), nil, req)
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) downtimeReasonUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req reasonReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateReasonReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	ctx := c.Request.Context()
	var notFound, system bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var isSystem, active bool
		if err := tx.QueryRow(ctx, `SELECT is_system, is_active FROM downtime_reasons WHERE id = $1 FOR UPDATE`, id).Scan(&isSystem, &active); err != nil {
			if err == pgx.ErrNoRows {
				notFound = true
				return nil
			}
			return err
		}
		if isSystem {
			system = true
			return nil
		}
		if req.IsActive != nil {
			active = *req.IsActive
		}
		if _, err := tx.Exec(ctx,
			`UPDATE downtime_reasons SET category_id = $2, name = $3, kind = $4, comment_required = $5, requires_fault = $6, is_active = $7, sort_order = $8 WHERE id = $1`,
			id, req.CategoryID, req.Name, req.Kind, req.CommentRequired, req.RequiresFault, active, req.SortOrder); err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "downtime.reason.update", "downtime_reason", itoa(id), nil, req)
		return nil
	})
	switch {
	case err != nil && isUnique(err):
		fail(c, http.StatusConflict, "Bu toifada bunday sabab mavjud")
	case err != nil && isFK(err):
		badRequest(c, "Toifa topilmadi")
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Sabab topilmadi")
	case system:
		fail(c, http.StatusForbidden, "Tizim sababini o'zgartirib bo'lmaydi")
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
