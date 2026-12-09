// Package printsvc label chop etish servisi (REJA.md 6.1): labellar ketma-ket, bittalab chop etiladi;
// har biri uchun unikal seriya olinadi, labels'ga yoziladi, chop etiladi va natija belgilanadi.
package printsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"mes/internal/labelprint"
	"mes/internal/serial"
)

type Service struct {
	DB  *pgxpool.Pool
	Loc *time.Location
	Log zerolog.Logger

	// Notify label natijasi yozilgach chaqiriladi (jonli panel uchun); nil bo'lishi mumkin.
	Notify func()
}

// Binding liniya printer bog'lamasi va unga ulangan shablonning joriy versiyasi.
type Binding struct {
	ID          int64
	LineID      int64
	LineName    string
	PrinterName string
	Language    string
	TemplateID  int64
	TemplateVer int
	Template    labelprint.Template
}

const bindingSQL = `
	SELECT lp.id, lp.line_id, l.name, lp.windows_printer_name, lp.print_language,
	       t.id, t.version, t.name, t.width_mm::float8, t.height_mm::float8, t.dpi, t.rotation_deg,
	       t.density, t.speed, t.gap_mm::float8, t.use_printer_defaults, t.size_only, t.definition
	FROM line_printers lp
	JOIN lines l ON l.id = lp.line_id
	JOIN label_templates t ON t.id = lp.label_template_id`

func scanBinding(row pgx.Row) (*Binding, error) {
	var b Binding
	var def []byte
	t := &b.Template
	err := row.Scan(&b.ID, &b.LineID, &b.LineName, &b.PrinterName, &b.Language,
		&b.TemplateID, &b.TemplateVer, &t.Name, &t.WidthMm, &t.HeightMm, &t.DPI, &t.PrintRotationDeg,
		&t.Density, &t.Speed, &t.GapMm, &t.UsePrinterDefaults, &t.SizeOnly, &def)
	if err != nil {
		return nil, err
	}
	t.ID = b.TemplateID
	t.Definition = json.RawMessage(def)
	return &b, nil
}

func (s *Service) LoadBinding(ctx context.Context, id int64) (*Binding, error) {
	b, err := scanBinding(s.DB.QueryRow(ctx, bindingSQL+` WHERE lp.id = $1`, id))
	if err == pgx.ErrNoRows {
		return nil, errors.New("printer bog'lamasi topilmadi")
	}
	return b, err
}

// Request bitta partiya chop etish so'rovi. Reja/smena/run tekshiruvlari chaqiruvchi tomonda bajariladi.
type Request struct {
	RunID        int64
	LineID       int64
	ProductID    int64
	OperatorID   int64
	BindingID    int64
	Copies       int
	ShiftName    string
	OperatorName string
	PlanNo       string
	// Guard har bir label oldidan chaqiriladi; xato qaytarsa partiya shu yerda to'xtaydi (masalan, run yopilgan).
	Guard func(ctx context.Context) error
}

type LabelResult struct {
	ID     int64  `json:"id"`
	Serial string `json:"serial"`
	Status string `json:"status"` // printed | failed
	Error  string `json:"error,omitempty"`
}

type Outcome struct {
	Requested int           `json:"requested"`
	Printed   int           `json:"printed"`
	Labels    []LabelResult `json:"labels"`
	Error     string        `json:"error,omitempty"`
}

// PrintBatch labellarni ketma-ket chop etadi. Birinchi xatoda to'xtaydi; hisob = printed yozuvlar.
// progress har bir label natijasidan keyin chaqiriladi (ixtiyoriy).
func (s *Service) PrintBatch(ctx context.Context, req Request, progress func(done, total int)) Outcome {
	out := Outcome{Requested: req.Copies, Labels: []LabelResult{}}
	b, err := s.LoadBinding(ctx, req.BindingID)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	if b.LineID != req.LineID {
		out.Error = "printer bog'lamasi bu liniyaga tegishli emas"
		return out
	}
	var name, prefix, idx1, idx2, comment string
	err = s.DB.QueryRow(ctx, `SELECT name, prefix, index1, index2, comment FROM products WHERE id = $1`, req.ProductID).
		Scan(&name, &prefix, &idx1, &idx2, &comment)
	if err != nil {
		out.Error = "model topilmadi"
		return out
	}
	for i := 0; i < req.Copies; i++ {
		if ctx.Err() != nil {
			out.Error = "so'rov bekor qilindi"
			return out
		}
		if req.Guard != nil {
			if gerr := req.Guard(ctx); gerr != nil {
				out.Error = gerr.Error()
				return out
			}
		}
		res := s.printOne(ctx, req, b, name, prefix, idx1, idx2, comment)
		out.Labels = append(out.Labels, res)
		if res.Status == "printed" {
			out.Printed++
		}
		if progress != nil {
			progress(len(out.Labels), req.Copies)
		}
		if res.Status != "printed" {
			out.Error = res.Error
			return out
		}
	}
	return out
}

func (s *Service) today() time.Time {
	n := time.Now().In(s.Loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, s.Loc)
}

func (s *Service) printOne(ctx context.Context, req Request, b *Binding, name, prefix, idx1, idx2, comment string) LabelResult {
	date := s.today()
	var labelID int64
	var ser string
	err := func() error {
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		var counter int
		if err := tx.QueryRow(ctx, `
			INSERT INTO serial_counters (prefix, counter_date, last_value) VALUES ($1, $2::date, 1)
			ON CONFLICT (prefix, counter_date) DO UPDATE SET last_value = serial_counters.last_value + 1
			RETURNING last_value`, prefix, date.Format("2006-01-02")).Scan(&counter); err != nil {
			return err
		}
		ser, err = serial.Build(prefix, date, counter, 0)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO labels (run_id, line_id, product_id, serial, name_snapshot, prefix_snapshot, index1_snapshot, index2_snapshot,
			                    operator_id, line_printer_id, printer_name, template_id, template_version, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'pending') RETURNING id`,
			req.RunID, req.LineID, req.ProductID, ser, name, prefix, idx1, idx2,
			req.OperatorID, b.ID, b.PrinterName, b.TemplateID, b.TemplateVer).Scan(&labelID); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}()
	if err != nil {
		return LabelResult{Status: "failed", Error: "seriya olib bo'lmadi: " + err.Error()}
	}

	data := labelprint.PrintData{
		Serial: ser, ProductName: name, Prefix: prefix, Index1: idx1, Index2: idx2, Comment: comment,
		Shift: req.ShiftName, LineName: b.LineName, OperatorName: req.OperatorName, PlanNo: req.PlanNo,
	}
	return s.submit(ctx, labelID, ser, b, data, req.LineID)
}

// submit labelni chop etadi va natijani labels/print_events'ga yozadi.
func (s *Service) submit(ctx context.Context, labelID int64, ser string, b *Binding, data labelprint.PrintData, lineID int64) LabelResult {
	res, perr := labelprint.Print(labelprint.Job{
		Template: b.Template, PrinterName: b.PrinterName, Language: b.Language, Copies: 1, Data: data.Map(),
	})
	meta, _ := json.Marshal(map[string]any{"render_ms": res.RenderMs, "submit_ms": res.SubmitMs, "spool_job_id": res.SpoolJobID, "template_version": b.TemplateVer})
	// natijani yozish so'rov bekor bo'lsa ham bajarilishi kerak
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if perr != nil {
		msg := perr.Error()
		_, _ = s.DB.Exec(wctx, `UPDATE labels SET status = 'failed', error = $2 WHERE id = $1`, labelID, msg)
		s.event(wctx, lineID, labelID, b, false, stageOf(msg), msg, meta)
		s.poke()
		return LabelResult{ID: labelID, Serial: ser, Status: "failed", Error: msg}
	}
	_, _ = s.DB.Exec(wctx, `UPDATE labels SET status = 'printed', printed_at = now() WHERE id = $1`, labelID)
	s.event(wctx, lineID, labelID, b, true, "ok", "", meta)
	s.poke()
	return LabelResult{ID: labelID, Serial: ser, Status: "printed"}
}

func stageOf(msg string) string {
	for _, st := range []string{"render", "payload", "spool", "file"} {
		if strings.Contains(msg, st+":") {
			return st
		}
	}
	if strings.Contains(msg, "printer tayyor emas") {
		return "health"
	}
	return "print"
}

func (s *Service) event(ctx context.Context, lineID, labelID int64, b *Binding, ok bool, stage, errMsg string, meta []byte) {
	_, err := s.DB.Exec(ctx, `
		INSERT INTO print_events (line_id, label_id, printer_name, language, ok, stage, error, meta)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb)`,
		lineID, labelID, b.PrinterName, b.Language, ok, stage, errMsg, string(meta))
	if err != nil {
		s.Log.Warn().Err(err).Msg("print_events yozilmadi")
	}
}

// Reprint chop etilgan labelni xuddi shu seriya bilan qayta chop etadi (hisob oshmaydi).
func (s *Service) Reprint(ctx context.Context, labelID, operatorID int64, bindingID int64, reason, shiftName, operatorName string) error {
	var ser, name, prefix, idx1, idx2, status string
	var lineID int64
	var comment string
	err := s.DB.QueryRow(ctx, `
		SELECT l.serial, l.name_snapshot, l.prefix_snapshot, l.index1_snapshot, l.index2_snapshot, l.status, l.line_id,
		       COALESCE((SELECT comment FROM products p WHERE p.id = l.product_id), '')
		FROM labels l WHERE l.id = $1`, labelID).Scan(&ser, &name, &prefix, &idx1, &idx2, &status, &lineID, &comment)
	if err == pgx.ErrNoRows {
		return errors.New("label topilmadi")
	}
	if err != nil {
		return err
	}
	if status != "printed" {
		return fmt.Errorf("faqat chop etilgan labelni qayta chop etish mumkin (holati: %s)", status)
	}
	b, err := s.LoadBinding(ctx, bindingID)
	if err != nil {
		return err
	}
	data := labelprint.PrintData{
		Serial: ser, ProductName: name, Prefix: prefix, Index1: idx1, Index2: idx2, Comment: comment,
		Shift: shiftName, LineName: b.LineName, OperatorName: operatorName,
	}
	res, perr := labelprint.Print(labelprint.Job{
		Template: b.Template, PrinterName: b.PrinterName, Language: b.Language, Copies: 1, Data: data.Map(),
	})
	meta, _ := json.Marshal(map[string]any{"reprint": true, "render_ms": res.RenderMs, "submit_ms": res.SubmitMs, "spool_job_id": res.SpoolJobID})
	if perr != nil {
		s.event(ctx, lineID, labelID, b, false, stageOf(perr.Error()), perr.Error(), meta)
		return perr
	}
	s.event(ctx, lineID, labelID, b, true, "ok", "", meta)
	_, err = s.DB.Exec(ctx, `INSERT INTO label_reprints (label_id, operator_id, reason, printer_name) VALUES ($1, $2, $3, $4)`,
		labelID, operatorID, reason, b.PrinterName)
	return err
}

// TestPrint namuna ma'lumot bilan chop etadi; hisobga kirmaydi, seriya hisoblagichiga tegmaydi.
func TestPrint(b *Binding) error {
	_, err := labelprint.Print(labelprint.Job{
		Template: b.Template, PrinterName: b.PrinterName, Language: b.Language, Copies: 1, Data: labelprint.SampleData().Map(),
	})
	return err
}

func (s *Service) poke() {
	if s.Notify != nil {
		s.Notify()
	}
}
