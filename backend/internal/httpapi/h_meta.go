package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"mes/internal/auth"
)

func (s *Server) metaPermissions(c *gin.Context) {
	c.JSON(http.StatusOK, auth.Catalog)
}

func (s *Server) metaConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"org_name":                  s.Cfg.OrgName,
		"dashboard_refresh_seconds": s.Cfg.DashboardRefreshSeconds,
		"print_batch_max":           s.Cfg.PrintBatchMax,
		"timezone":                  s.Cfg.TZ,
	})
}

func (s *Server) metaLines(c *gin.Context) {
	rows, err := s.DB.Query(c.Request.Context(),
		`SELECT id, code, name FROM lines WHERE is_active AND NOT is_archived ORDER BY sort_order, code`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id int64
		var code, name string
		if err := rows.Scan(&id, &code, &name); err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, gin.H{"id": id, "code": code, "name": name})
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) metaProducts(c *gin.Context) {
	q := "%" + trim(c.Query("q")) + "%"
	limit := 50
	if n, err := strconv.Atoi(c.Query("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	rows, err := s.DB.Query(c.Request.Context(),
		`SELECT id, prefix, name FROM products
		 WHERE deleted_at IS NULL AND (prefix ILIKE $1 OR name ILIKE $1)
		 ORDER BY prefix LIMIT $2`, q, limit)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id int64
		var prefix, name string
		if err := rows.Scan(&id, &prefix, &name); err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, gin.H{"id": id, "prefix": prefix, "name": name})
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) metaDowntimeReasons(c *gin.Context) {
	rows, err := s.DB.Query(c.Request.Context(),
		`SELECT r.id, r.name, r.kind, r.comment_required, r.requires_fault, c.id, c.name
		 FROM downtime_reasons r JOIN downtime_categories c ON c.id = r.category_id
		 WHERE r.is_active AND NOT r.is_system
		 ORDER BY c.sort_order, c.name, r.sort_order, r.name`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id, catID int64
		var name, kind, catName string
		var commentRequired, requiresFault bool
		if err := rows.Scan(&id, &name, &kind, &commentRequired, &requiresFault, &catID, &catName); err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, gin.H{"id": id, "name": name, "kind": kind, "comment_required": commentRequired, "requires_fault": requiresFault, "category_id": catID, "category": catName})
	}
	c.JSON(http.StatusOK, out)
}

// metaFaults nosozlik turlari: ?reason_id= sabab bilan eng ko'p ishlatilganlari birinchi; har biri uchun oldin qo'llangan yechimlar.
func (s *Server) metaFaults(c *gin.Context) {
	reasonID, _ := strconv.ParseInt(c.Query("reason_id"), 10, 64)
	out, err := s.Op.Faults(c.Request.Context(), reasonID)
	if err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
