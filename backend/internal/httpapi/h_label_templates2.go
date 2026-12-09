package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"mes/internal/labelprint"
)

func (s *Server) saveTemplateVersion(ctx context.Context, tx pgx.Tx, id int64, version int, req templateReq, userID int64) error {
	snap, _ := json.Marshal(req)
	_, err := tx.Exec(ctx,
		`INSERT INTO label_template_versions (template_id, version, snapshot, created_by) VALUES ($1, $2, $3::jsonb, $4)`,
		id, version, string(snap), userID)
	return err
}

func (s *Server) templateUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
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
	var notFound bool
	var version int
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		old, err := scanTemplate(tx.QueryRow(ctx, `SELECT `+templateCols+`, t.definition FROM label_templates t WHERE t.id = $1 AND t.is_active FOR UPDATE OF t`, id), true)
		if err == pgx.ErrNoRows {
			notFound = true
			return nil
		}
		if err != nil {
			return err
		}
		version = old.Version
		var a, b any
		_ = json.Unmarshal(old.Definition, &a)
		_ = json.Unmarshal(req.Definition, &b)
		oldJ, _ := json.Marshal(a)
		newJ, _ := json.Marshal(b)
		changed := !bytes.Equal(oldJ, newJ) || old.WidthMm != req.WidthMm || old.HeightMm != req.HeightMm || old.DPI != req.DPI ||
			old.RotationDeg != req.RotationDeg || old.Density != req.Density || old.Speed != req.Speed || old.GapMm != req.GapMm ||
			old.UsePrinterDefaults != req.UsePrinterDefaults || old.SizeOnly != req.SizeOnly
		if changed {
			version++
		}
		if _, err := tx.Exec(ctx, `
			UPDATE label_templates SET name = $2, width_mm = $3, height_mm = $4, dpi = $5, rotation_deg = $6, density = $7, speed = $8,
			       gap_mm = $9, use_printer_defaults = $10, size_only = $11, definition = $12::jsonb, version = $13, updated_at = now()
			WHERE id = $1`,
			id, req.Name, req.WidthMm, req.HeightMm, req.DPI, req.RotationDeg, req.Density, req.Speed, req.GapMm,
			req.UsePrinterDefaults, req.SizeOnly, string(req.Definition), version); err != nil {
			return err
		}
		if changed {
			if err := s.saveTemplateVersion(ctx, tx, id, version, req, cur(c).ID); err != nil {
				return err
			}
		}
		s.audit(ctx, tx, cur(c).ID, "label_template.update", "label_template", itoa(id), nil, gin.H{"name": req.Name, "version": version})
		return nil
	})
	switch {
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Shablon topilmadi")
	default:
		c.JSON(http.StatusOK, gin.H{"id": id, "version": version})
	}
}

func (s *Server) templateCopy(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var newID int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO label_templates (name, width_mm, height_mm, dpi, rotation_deg, density, speed, gap_mm, use_printer_defaults, size_only, definition)
			SELECT name || ' (nusxa)', width_mm, height_mm, dpi, rotation_deg, density, speed, gap_mm, use_printer_defaults, size_only, definition
			FROM label_templates WHERE id = $1 AND is_active RETURNING id`, id).Scan(&newID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO label_template_versions (template_id, version, snapshot, created_by)
			SELECT id, 1, jsonb_build_object('name', name, 'width_mm', width_mm, 'height_mm', height_mm, 'dpi', dpi, 'rotation_deg', rotation_deg,
			       'density', density, 'speed', speed, 'gap_mm', gap_mm, 'use_printer_defaults', use_printer_defaults, 'size_only', size_only, 'definition', definition), $2
			FROM label_templates WHERE id = $1`, newID, cur(c).ID)
		return err
	})
	if err == pgx.ErrNoRows {
		fail(c, http.StatusNotFound, "Shablon topilmadi")
		return
	}
	if err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": newID})
}

// templateDelete shablonni arxivlaydi; printerga bog'langan bo'lsa rad etadi.
func (s *Server) templateDelete(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var bound bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM line_printers WHERE label_template_id = $1)`, id).Scan(&bound); err != nil {
		s.internal(c, err)
		return
	}
	if bound {
		fail(c, http.StatusConflict, "Shablon printer bog'lamasida ishlatilmoqda: avval bog'lamani o'zgartiring yoki o'chiring")
		return
	}
	tag, err := s.DB.Exec(ctx, `UPDATE label_templates SET is_active = FALSE, updated_at = now() WHERE id = $1 AND is_active`, id)
	if err != nil {
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Shablon topilmadi")
		return
	}
	s.audit(ctx, s.DB, cur(c).ID, "label_template.delete", "label_template", itoa(id), nil, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// templatePreview saqlanmagan dizaynni ham haqiqiy chop etish renderi bilan PNG qilib qaytaradi.
func (s *Server) templatePreview(c *gin.Context) {
	var req templateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateTemplateReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	png, err := labelprint.PreviewPNG(req.toTemplate(0), labelprint.SampleData().Map())
	if err != nil {
		badRequest(c, "Preview yaratib bo'lmadi: "+err.Error())
		return
	}
	c.Data(http.StatusOK, "image/png", png)
}

// templateImageUpload logo/rasm yuklaydi; src qaytariladi (element.src ga qo'yiladi).
func (s *Server) templateImageUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		badRequest(c, "Rasm faylini tanlang (3 MB gacha)")
		return
	}
	f, err := fh.Open()
	if err != nil {
		badRequest(c, "Faylni o'qib bo'lmadi")
		return
	}
	defer f.Close()
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(f); err != nil {
		badRequest(c, "Faylni o'qib bo'lmadi")
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil || (format != "png" && format != "jpeg") {
		badRequest(c, "Faqat PNG yoki JPEG rasm qabul qilinadi")
		return
	}
	if cfg.Width > 4000 || cfg.Height > 4000 {
		badRequest(c, "Rasm o'lchami 4000x4000 pikseldan oshmasligi kerak")
		return
	}
	ext := ".png"
	if format == "jpeg" {
		ext = ".jpg"
	}
	if err := os.MkdirAll(labelprint.UploadDir, 0o755); err != nil {
		s.internal(c, err)
		return
	}
	name := uuid.NewString() + ext
	if err := os.WriteFile(filepath.Join(labelprint.UploadDir, name), buf.Bytes(), 0o644); err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"src": "/uploads/labels/" + name, "width": cfg.Width, "height": cfg.Height})
}

type bindingDef struct {
	Group string `json:"group"`
	Key   string `json:"key"`
	Label string `json:"label"`
}

// templateBindings muharrirda tanlanadigan o'zgaruvchilar (REJA.md 7.1).
func (s *Server) templateBindings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"bindings": []bindingDef{
			{"Model", "product.name", "Model nomi"},
			{"Model", "product.prefix", "Model prefiksi"},
			{"Model", "product.index1", "Indeks 1"},
			{"Model", "product.index2", "Indeks 2"},
			{"Model", "product.comment", "Izoh"},
			{"Mahsulot", "serial", "Seriya raqami"},
			{"Sana", "today", "Bugungi sana (formatli)"},
			{"Sana", "now", "Sana va soat"},
			{"Sana", "shift", "Smena"},
			{"Ishlab chiqarish", "line.name", "Liniya nomi"},
			{"Ishlab chiqarish", "operator.name", "Operator"},
			{"Ishlab chiqarish", "plan.no", "Reja raqami"},
		},
		"date_formats": []string{"DD.MM.YYYY", "DD.MM.YY", "DD/MM/YYYY", "YYYY-MM-DD", "YYYY-MM-DD HH24:MI"},
		"fonts":        []string{"arial", "segoe", "tahoma", "calibri", "consola"},
	})
}
