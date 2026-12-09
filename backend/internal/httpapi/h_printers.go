package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/labelprint"
	"mes/internal/printsvc"
)

type windowsPrinterDTO struct {
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	Language  string `json:"language"` // aniqlangan til (tspl | zpl | gdi)
	Driver    string `json:"driver"`
	Reason    string `json:"reason"`
}

// printersWindows server kompyuteriga o'rnatilgan printerlar va drayverdan aniqlangan chop etish tili.
func (s *Server) printersWindows(c *gin.Context) {
	list, host, err := labelprint.LocalInstalledPrinters()
	if err != nil {
		fail(c, http.StatusServiceUnavailable, "Printerlar ro'yxatini olib bo'lmadi: "+err.Error())
		return
	}
	refresh := c.Query("refresh") == "1"
	out := make([]windowsPrinterDTO, 0, len(list))
	for _, p := range list {
		if refresh {
			labelprint.InvalidatePrinterLanguageCache(p.Name)
		}
		lang, driver, reason := labelprint.DetectPrinterLanguage(p.Name)
		out = append(out, windowsPrinterDTO{Name: p.Name, IsDefault: p.IsDefault, Language: lang, Driver: driver, Reason: reason})
	}
	c.JSON(http.StatusOK, gin.H{"printers": out, "host": host})
}

type bindingDTO struct {
	ID           int64  `json:"id"`
	LineID       int64  `json:"line_id"`
	LineCode     string `json:"line_code"`
	LineName     string `json:"line_name"`
	PrinterName  string `json:"printer_name"`
	TemplateID   int64  `json:"label_template_id"`
	TemplateName string `json:"label_template_name"`
	Language     string `json:"print_language"`
	Found        bool   `json:"found"`
}

func (s *Server) printersList(c *gin.Context) {
	rows, err := s.DB.Query(c.Request.Context(), `
		SELECT lp.id, lp.line_id, l.code, l.name, lp.windows_printer_name, lp.label_template_id, t.name, lp.print_language
		FROM line_printers lp JOIN lines l ON l.id = lp.line_id JOIN label_templates t ON t.id = lp.label_template_id
		ORDER BY l.sort_order, lower(l.code), lp.id`)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	installed := map[string]bool{}
	if list, _, err := labelprint.LocalInstalledPrinters(); err == nil {
		for _, p := range list {
			installed[strings.ToLower(p.Name)] = true
		}
	}
	out := []bindingDTO{}
	for rows.Next() {
		var b bindingDTO
		if err := rows.Scan(&b.ID, &b.LineID, &b.LineCode, &b.LineName, &b.PrinterName, &b.TemplateID, &b.TemplateName, &b.Language); err != nil {
			s.internal(c, err)
			return
		}
		b.Found = installed[strings.ToLower(b.PrinterName)] || labelprint.IsLabelFileSink(b.PrinterName)
		out = append(out, b)
	}
	c.JSON(http.StatusOK, out)
}

type bindingReq struct {
	LineID     int64  `json:"line_id"`
	Printer    string `json:"printer_name"`
	TemplateID int64  `json:"label_template_id"`
	Language   string `json:"print_language"`
}

func validateBindingReq(r *bindingReq) string {
	r.Printer = trim(r.Printer)
	r.Language = strings.ToLower(trim(r.Language))
	if r.LineID <= 0 {
		return "Liniyani tanlang"
	}
	if r.Printer == "" {
		return "Printerni tanlang"
	}
	if r.TemplateID <= 0 {
		return "Label shablonini tanlang"
	}
	switch r.Language {
	case "tspl", "zpl":
	case "gdi":
		return "GDI chop etish tili hozircha qo'llab-quvvatlanmaydi: TSPL yoki ZPL tanlang"
	default:
		return "Chop etish tili tspl yoki zpl bo'lishi kerak"
	}
	return ""
}

func (s *Server) bindingChecks(c *gin.Context, r bindingReq) bool {
	ctx := c.Request.Context()
	var lineOK, tplOK bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM lines WHERE id = $1 AND NOT is_archived)`, r.LineID).Scan(&lineOK); err != nil {
		s.internal(c, err)
		return false
	}
	if !lineOK {
		badRequest(c, "Liniya topilmadi")
		return false
	}
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM label_templates WHERE id = $1 AND is_active)`, r.TemplateID).Scan(&tplOK); err != nil {
		s.internal(c, err)
		return false
	}
	if !tplOK {
		badRequest(c, "Label shabloni topilmadi")
		return false
	}
	return true
}

func (s *Server) printerCreate(c *gin.Context) {
	var req bindingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateBindingReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	if !s.bindingChecks(c, req) {
		return
	}
	var id int64
	err := s.DB.QueryRow(c.Request.Context(),
		`INSERT INTO line_printers (line_id, windows_printer_name, label_template_id, print_language) VALUES ($1, $2, $3, $4) RETURNING id`,
		req.LineID, req.Printer, req.TemplateID, req.Language).Scan(&id)
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bu liniya uchun shu printer va shablon bog'lamasi allaqachon bor")
			return
		}
		s.internal(c, err)
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "printer.create", "line_printer", itoa(id), nil, req)
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) printerUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req bindingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateBindingReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	if !s.bindingChecks(c, req) {
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(),
		`UPDATE line_printers SET line_id = $2, windows_printer_name = $3, label_template_id = $4, print_language = $5, updated_at = now() WHERE id = $1`,
		id, req.LineID, req.Printer, req.TemplateID, req.Language)
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bu liniya uchun shu printer va shablon bog'lamasi allaqachon bor")
			return
		}
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Bog'lama topilmadi")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "printer.update", "line_printer", itoa(id), nil, req)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) printerDelete(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(), `DELETE FROM line_printers WHERE id = $1`, id)
	if err != nil {
		if isFK(err) {
			fail(c, http.StatusConflict, "Bu bog'lama bilan label chop etilgan: o'chirib bo'lmaydi, o'zgartiring")
			return
		}
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Bog'lama topilmadi")
		return
	}
	s.audit(c.Request.Context(), s.DB, cur(c).ID, "printer.delete", "line_printer", itoa(id), nil, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// printerTest namuna ma'lumot bilan chop etadi (hisobga kirmaydi). Saqlangan bog'lama (id) yoki
// saqlashdan oldin tekshirish uchun printer/shablon/til parametrlari beriladi.
func (s *Server) printerTest(c *gin.Context) {
	ctx := c.Request.Context()
	var b *printsvc.Binding
	if idStr := c.Param("id"); idStr != "" {
		id, ok := pathID(c, "id")
		if !ok {
			return
		}
		var err error
		if b, err = s.Print.LoadBinding(ctx, id); err != nil {
			fail(c, http.StatusNotFound, err.Error())
			return
		}
	} else {
		var req bindingReq
		if err := c.ShouldBindJSON(&req); err != nil {
			badRequest(c, "So'rov noto'g'ri")
			return
		}
		req.LineID = 1 // faqat tekshiruv o'tishi uchun; test chop etishda liniya ishlatilmaydi
		if msg := validateBindingReq(&req); msg != "" {
			badRequest(c, msg)
			return
		}
		t, err := scanTemplate(s.DB.QueryRow(ctx, `SELECT `+templateCols+`, t.definition FROM label_templates t WHERE t.id = $1 AND t.is_active`, req.TemplateID), true)
		if err == pgx.ErrNoRows {
			badRequest(c, "Label shabloni topilmadi")
			return
		}
		if err != nil {
			s.internal(c, err)
			return
		}
		b = &printsvc.Binding{
			PrinterName: req.Printer, Language: req.Language, TemplateID: t.ID, TemplateVer: t.Version,
			Template: templateReq{
				Name: t.Name, WidthMm: t.WidthMm, HeightMm: t.HeightMm, DPI: t.DPI, RotationDeg: t.RotationDeg, Density: t.Density,
				Speed: t.Speed, GapMm: t.GapMm, UsePrinterDefaults: t.UsePrinterDefaults, SizeOnly: t.SizeOnly, Definition: t.Definition,
			}.toTemplate(t.ID),
		}
	}
	if err := printsvc.TestPrint(b); err != nil {
		fail(c, http.StatusBadGateway, "Test chop etilmadi: "+err.Error())
		return
	}
	s.audit(ctx, s.DB, cur(c).ID, "printer.test", "line_printer", c.Param("id"), nil, gin.H{"printer": b.PrinterName})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
