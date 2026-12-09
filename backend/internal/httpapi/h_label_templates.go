package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/labelprint"
)

type templateDTO struct {
	ID                 int64           `json:"id"`
	Name               string          `json:"name"`
	WidthMm            float64         `json:"width_mm"`
	HeightMm           float64         `json:"height_mm"`
	DPI                int             `json:"dpi"`
	RotationDeg        int             `json:"rotation_deg"`
	Density            int             `json:"density"`
	Speed              int             `json:"speed"`
	GapMm              float64         `json:"gap_mm"`
	UsePrinterDefaults bool            `json:"use_printer_defaults"`
	SizeOnly           bool            `json:"size_only"`
	Version            int             `json:"version"`
	IsActive           bool            `json:"is_active"`
	Bindings           int             `json:"bindings"`
	Definition         json.RawMessage `json:"definition,omitempty"`
}

const templateCols = `t.id, t.name, t.width_mm::float8, t.height_mm::float8, t.dpi, t.rotation_deg, t.density, t.speed, t.gap_mm::float8,
	t.use_printer_defaults, t.size_only, t.version, t.is_active, (SELECT count(*) FROM line_printers lp WHERE lp.label_template_id = t.id)`

func scanTemplate(row pgx.Row, withDef bool) (templateDTO, error) {
	var t templateDTO
	dest := []any{&t.ID, &t.Name, &t.WidthMm, &t.HeightMm, &t.DPI, &t.RotationDeg, &t.Density, &t.Speed, &t.GapMm,
		&t.UsePrinterDefaults, &t.SizeOnly, &t.Version, &t.IsActive, &t.Bindings}
	var def []byte
	if withDef {
		dest = append(dest, &def)
	}
	err := row.Scan(dest...)
	if withDef {
		t.Definition = json.RawMessage(def)
	}
	return t, err
}

func (s *Server) templatesList(c *gin.Context) {
	rows, err := s.DB.Query(c.Request.Context(), `SELECT `+templateCols+` FROM label_templates t WHERE t.is_active ORDER BY lower(t.name)`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	out := []templateDTO{}
	for rows.Next() {
		t, err := scanTemplate(rows, false)
		if err != nil {
			s.internal(c, err)
			return
		}
		out = append(out, t)
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) templateGet(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	t, err := scanTemplate(s.DB.QueryRow(c.Request.Context(), `SELECT `+templateCols+`, t.definition FROM label_templates t WHERE t.id = $1`, id), true)
	if err == pgx.ErrNoRows {
		fail(c, http.StatusNotFound, "Shablon topilmadi")
		return
	}
	if err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

type templateReq struct {
	Name               string          `json:"name"`
	WidthMm            float64         `json:"width_mm"`
	HeightMm           float64         `json:"height_mm"`
	DPI                int             `json:"dpi"`
	RotationDeg        int             `json:"rotation_deg"`
	Density            int             `json:"density"`
	Speed              int             `json:"speed"`
	GapMm              float64         `json:"gap_mm"`
	UsePrinterDefaults bool            `json:"use_printer_defaults"`
	SizeOnly           bool            `json:"size_only"`
	Definition         json.RawMessage `json:"definition"`
}

func validateTemplateReq(r *templateReq) string {
	r.Name = trim(r.Name)
	if r.Name == "" {
		return "Shablon nomini kiriting"
	}
	if r.WidthMm < 5 || r.WidthMm > 500 || r.HeightMm < 5 || r.HeightMm > 500 {
		return "Label o'lchami 5 dan 500 mm gacha bo'lishi kerak"
	}
	if r.DPI == 0 {
		r.DPI = 300
	}
	if r.DPI != 203 && r.DPI != 300 && r.DPI != 600 {
		return "DPI 203, 300 yoki 600 bo'lishi kerak"
	}
	if r.RotationDeg != 0 && r.RotationDeg != 90 {
		return "Burish 0 yoki 90 daraja bo'lishi kerak"
	}
	if r.Density < 0 || r.Density > 15 {
		return "Density 0 dan 15 gacha bo'lishi kerak"
	}
	if r.Speed < 0 || r.Speed > 12 {
		return "Tezlik 0 dan 12 gacha bo'lishi kerak"
	}
	if r.GapMm < 0 || r.GapMm > 20 {
		return "Gap 0 dan 20 mm gacha bo'lishi kerak"
	}
	if len(r.Definition) == 0 {
		r.Definition = json.RawMessage(`{"version":1,"elements":[]}`)
	}
	var def struct {
		Elements []json.RawMessage `json:"elements"`
	}
	if err := json.Unmarshal(r.Definition, &def); err != nil {
		return "Shablon dizayni noto'g'ri formatda"
	}
	if len(def.Elements) > 300 {
		return "Elementlar soni 300 tadan oshmasligi kerak"
	}
	return ""
}

func (r templateReq) toTemplate(id int64) labelprint.Template {
	return labelprint.Template{
		ID: id, Name: r.Name, WidthMm: r.WidthMm, HeightMm: r.HeightMm, DPI: r.DPI, PrintRotationDeg: r.RotationDeg,
		Density: r.Density, Speed: r.Speed, GapMm: r.GapMm, UsePrinterDefaults: r.UsePrinterDefaults, SizeOnly: r.SizeOnly,
		Definition: r.Definition,
	}
}

func (s *Server) templateCreate(c *gin.Context) {
	var req templateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateTemplateReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	ctx := c.Request.Context()
	var id int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO label_templates (name, width_mm, height_mm, dpi, rotation_deg, density, speed, gap_mm, use_printer_defaults, size_only, definition)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb) RETURNING id`,
			req.Name, req.WidthMm, req.HeightMm, req.DPI, req.RotationDeg, req.Density, req.Speed, req.GapMm,
			req.UsePrinterDefaults, req.SizeOnly, string(req.Definition)).Scan(&id); err != nil {
			return err
		}
		return s.saveTemplateVersion(ctx, tx, id, 1, req, cur(c).ID)
	})
	if err != nil {
		s.internal(c, err)
		return
	}
	s.audit(ctx, s.DB, cur(c).ID, "label_template.create", "label_template", itoa(id), nil, gin.H{"name": req.Name})
	c.JSON(http.StatusCreated, gin.H{"id": id, "version": 1})
}
