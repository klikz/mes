package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type faultAdminDTO struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	IsActive  bool       `json:"is_active"`
	Uses      int        `json:"uses"`
	LastUsed  *time.Time `json:"last_used"`
	Open      int        `json:"unresolved"` // yechimi kiritilmagan yopilgan to'xtalishlar
	Solutions []any      `json:"solutions"`
}

// faultsList admin uchun: nosozlik turlari, necha marta ishlatilgani va qo'llangan yechimlar.
func (s *Server) faultsList(c *gin.Context) {
	ctx := c.Request.Context()
	rows, err := s.DB.Query(ctx, `
		SELECT f.id, f.name, f.is_active, count(d.id), max(d.started_at),
		       count(d.id) FILTER (WHERE d.ended_at IS NOT NULL AND trim(d.resolution) = '')
		FROM fault_types f LEFT JOIN downtimes d ON d.fault_id = f.id
		GROUP BY f.id, f.name, f.is_active ORDER BY f.is_active DESC, count(d.id) DESC, lower(f.name)`)
	if err != nil {
		s.internal(c, err)
		return
	}
	out := []faultAdminDTO{}
	for rows.Next() {
		var f faultAdminDTO
		if err := rows.Scan(&f.ID, &f.Name, &f.IsActive, &f.Uses, &f.LastUsed, &f.Open); err != nil {
			rows.Close()
			s.internal(c, err)
			return
		}
		f.Solutions = []any{}
		out = append(out, f)
	}
	rows.Close()
	faults, err := s.Op.Faults(ctx, 0) // faqat faol bo'lganlar uchun yechimlar tavsiyasi
	if err == nil {
		byID := map[int64][]any{}
		for _, f := range faults {
			for _, sol := range f.Solutions {
				byID[f.ID] = append(byID[f.ID], sol)
			}
		}
		for i := range out {
			if v, ok := byID[out[i].ID]; ok {
				out[i].Solutions = v
			}
		}
	}
	c.JSON(http.StatusOK, out)
}

func normalizeFaultName(n string) (string, string) {
	n = strings.Join(strings.Fields(n), " ")
	if l := len([]rune(n)); l < 3 || l > 120 {
		return "", "Nosozlik nomi 3 dan 120 belgigacha bo'lishi kerak"
	}
	return n, ""
}

func (s *Server) faultCreate(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	name, msg := normalizeFaultName(req.Name)
	if msg != "" {
		badRequest(c, msg)
		return
	}
	var id int64
	err := s.DB.QueryRow(c.Request.Context(), `INSERT INTO fault_types (name, created_by) VALUES ($1, $2) RETURNING id`, name, cur(c).ID).Scan(&id)
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bunday nosozlik turi allaqachon bor")
			return
		}
		s.internal(c, err)
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "fault.create", "fault_type", itoa(id), nil, gin.H{"name": name})
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

// faultUpdate nomini o'zgartiradi yoki yashiradi (yashirilgani operator ro'yxatida chiqmaydi, tarix saqlanadi).
func (s *Server) faultUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Name     string `json:"name"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	name, msg := normalizeFaultName(req.Name)
	if msg != "" {
		badRequest(c, msg)
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	tag, err := s.DB.Exec(c.Request.Context(), `UPDATE fault_types SET name = $2, is_active = $3 WHERE id = $1`, id, name, active)
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bunday nosozlik turi allaqachon bor")
			return
		}
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Nosozlik topilmadi")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "fault.update", "fault_type", itoa(id), nil, gin.H{"name": name, "is_active": active})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
