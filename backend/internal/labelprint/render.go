package labelprint

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/datamatrix"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
	"github.com/fogleman/gg"
	"golang.org/x/image/font"
)

// Template chop etiladigan shablon (bazadagi label_templates qatori).
type Template struct {
	ID                 int64
	Name               string
	WidthMm            float64
	HeightMm           float64
	DPI                int
	PrintRotationDeg   int
	Density            int
	Speed              int
	GapMm              float64
	UsePrinterDefaults bool
	SizeOnly           bool
	Definition         json.RawMessage
}

type labelDefinition struct {
	Version  int            `json:"version"`
	Elements []labelElement `json:"elements"`
}

type labelTableCell struct {
	DataSource string  `json:"dataSource"`
	Binding    string  `json:"binding"`
	StaticText string  `json:"staticText"`
	Prefix     string  `json:"prefix"`
	FontSize   float64 `json:"fontSize"`
	FontFamily string  `json:"fontFamily"`
	DateFormat string  `json:"dateFormat"`
	FontWeight string  `json:"fontWeight"`
	Align      string  `json:"align"`
	FillColor  string  `json:"fillColor"`
}

type labelElement struct {
	ID          string           `json:"id"`
	Type        string           `json:"type"`
	X           float64          `json:"x"`
	Y           float64          `json:"y"`
	Width       float64          `json:"width"`
	Height      float64          `json:"height"`
	DataSource  string           `json:"dataSource"`
	Binding     string           `json:"binding"`
	StaticText  string           `json:"staticText"`
	Prefix      string           `json:"prefix"`
	FontSize    float64          `json:"fontSize"`
	FontFamily  string           `json:"fontFamily"`
	DateFormat  string           `json:"dateFormat"`
	FontWeight  string           `json:"fontWeight"`
	Align       string           `json:"align"`
	Format      string           `json:"format"`
	Src         string           `json:"src"`
	StrokeWidth float64          `json:"strokeWidth"`
	FillColor   string           `json:"fillColor"`
	Orientation string           `json:"orientation"`
	Rows        int              `json:"rows"`
	Cols        int              `json:"cols"`
	Cells       []labelTableCell `json:"cells"`
	ColWidths   []float64        `json:"colWidths"`
	ZIndex      int              `json:"zIndex"`
	RotationDeg int              `json:"rotationDeg"`
}

func parseLabelDefinition(raw json.RawMessage) (labelDefinition, error) {
	definition := labelDefinition{Version: 1, Elements: []labelElement{}}
	if len(raw) == 0 {
		return definition, nil
	}
	if err := json.Unmarshal(raw, &definition); err != nil {
		return definition, fmt.Errorf("shablon o'qilmadi: %w", err)
	}
	if definition.Elements == nil {
		definition.Elements = []labelElement{}
	}
	return definition, nil
}

func RenderLabelV2PNG(template Template, data map[string]any) ([]byte, error) {
	definition, err := parseLabelDefinition(template.Definition)
	if err != nil {
		return nil, err
	}
	img, err := renderLabelImage(template, definition, data)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderLabelV2PreviewDataURL(template Template, data map[string]any) (string, int, int, error) {
	pngBytes, err := RenderLabelV2PNG(template, data)
	if err != nil {
		return "", 0, 0, err
	}
	if normalizePrintRotationDeg(template.PrintRotationDeg) == 90 {
		img, decodeErr := decodePNGToImage(pngBytes)
		if decodeErr != nil {
			return "", 0, 0, decodeErr
		}
		img = rotateImage90CW(img)
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, img); err != nil {
			return "", 0, 0, err
		}
		pngBytes = buf.Bytes()
	}
	dpi := template.DPI
	if dpi <= 0 {
		dpi = 203
	}
	widthMm, heightMm := effectiveLabelDimensions(template.WidthMm, template.HeightMm, template.PrintRotationDeg)
	widthPx := int(mmToDots(widthMm, dpi))
	heightPx := int(mmToDots(heightMm, dpi))
	encoded := base64.StdEncoding.EncodeToString(pngBytes)
	return "data:image/png;base64," + encoded, widthPx, heightPx, nil
}

func resolveLabelBinding(data map[string]any, binding string) string {
	if binding == "" {
		return ""
	}
	parts := strings.Split(binding, ".")
	var current any = data
	for _, part := range parts {
		asMap, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = asMap[part]
	}
	if current == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(current))
}

func sanitizeLabelFilenamePart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "label"
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	result := replacer.Replace(value)
	if len(result) > 80 {
		result = result[:80]
	}
	return result
}

func truncateLabelString(value string, maxLen int) string {
	value = strings.TrimSpace(value)
	if maxLen <= 0 || len(value) <= maxLen {
		return value
	}
	return value[:maxLen]
}

func formatLabelDate(t time.Time, format string) string {
	if strings.TrimSpace(format) == "" {
		format = "DD.MM.YYYY"
	}
	layout := format
	// Longer tokens first so HH24/MI are not broken by shorter replacements.
	layout = strings.ReplaceAll(layout, "YYYY", "2006")
	layout = strings.ReplaceAll(layout, "YY", "06")
	layout = strings.ReplaceAll(layout, "DD", "02")
	layout = strings.ReplaceAll(layout, "HH24", "15")
	layout = strings.ReplaceAll(layout, "MI", "04")
	layout = strings.ReplaceAll(layout, "MM", "01")
	return t.Format(layout)
}

func inferLabelDataSource(el labelElement) string {
	if ds := strings.ToLower(strings.TrimSpace(el.DataSource)); ds != "" {
		return ds
	}
	if el.Type == "barcode" || el.Type == "datamatrix" || el.Type == "qrcode" {
		return "backend"
	}
	if el.Binding != "" {
		return "backend"
	}
	return "static"
}

func resolveLabelElementText(data map[string]any, el labelElement) string {
	dataSource := inferLabelDataSource(el)
	if dataSource == "backend" && el.Binding != "" {
		if value, ok := resolveDerivedBinding(data, el.Binding, el.DateFormat); ok {
			return el.Prefix + value
		}
		value := resolveLabelBinding(data, el.Binding)
		if value != "" {
			return el.Prefix + value
		}
		return el.Prefix
	}
	if el.StaticText != "" {
		return el.StaticText
	}
	return ""
}

func resolveLabelImageSource(data map[string]any, el labelElement) string {
	dataSource := inferLabelDataSource(el)
	if dataSource == "backend" && strings.TrimSpace(el.Binding) != "" {
		value := resolveLabelBinding(data, el.Binding)
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return strings.TrimSpace(el.Src)
}

func resolveTableCellText(data map[string]any, cell labelTableCell, defaultDateFormat string) string {
	dataSource := cell.DataSource
	if dataSource == "" {
		if cell.Binding != "" {
			dataSource = "backend"
		} else {
			dataSource = "static"
		}
	}
	if dataSource == "backend" && cell.Binding != "" {
		dateFormat := cell.DateFormat
		if strings.TrimSpace(dateFormat) == "" {
			dateFormat = defaultDateFormat
		}
		if value, ok := resolveDerivedBinding(data, cell.Binding, dateFormat); ok {
			return cell.Prefix + value
		}
		value := resolveLabelBinding(data, cell.Binding)
		if value != "" {
			return cell.Prefix + value
		}
		return cell.Prefix
	}
	return cell.StaticText
}

func mmToDots(mm float64, dpi int) float64 {
	return mm / 25.4 * float64(dpi)
}

func sortElementsForRender(elements []labelElement) []labelElement {
	backgrounds := make([]labelElement, 0, len(elements))
	foreground := make([]labelElement, 0, len(elements))
	for _, el := range elements {
		switch el.Type {
		case "text", "barcode", "datamatrix", "qrcode":
			foreground = append(foreground, el)
		default:
			backgrounds = append(backgrounds, el)
		}
	}
	sort.SliceStable(backgrounds, func(i, j int) bool {
		return backgrounds[i].ZIndex < backgrounds[j].ZIndex
	})
	sort.SliceStable(foreground, func(i, j int) bool {
		return foreground[i].ZIndex < foreground[j].ZIndex
	})
	return append(backgrounds, foreground...)
}

func renderLabelImage(template Template, definition labelDefinition, data map[string]any) (image.Image, error) {
	dpi := template.DPI
	if dpi <= 0 {
		dpi = 203
	}

	width := int(mmToDots(template.WidthMm, dpi))
	height := int(mmToDots(template.HeightMm, dpi))
	if width <= 0 || height <= 0 {
		return nil, errors.New("noto'g'ri etiketka o'lchami")
	}

	dc := gg.NewContext(width, height)
	dc.SetColor(color.White)
	dc.Clear()

	elements := sortElementsForRender(append([]labelElement(nil), definition.Elements...))

	fc := newLabelFontCache()
	for _, el := range elements {
		if err := drawLabelElement(dc, fc, el, data, dpi); err != nil {
			return nil, err
		}
	}

	return dc.Image(), nil
}

// Ubuntu shriftlari; Liberation o'lchamlari Arial bilan bir xil.
const (
	linuxSansFont     = "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf"
	linuxMonoFont     = "/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf"
	linuxFallbackFont = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
)

func firstExistingFont(paths ...string) string {
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func resolveBundledFont(relPath string) string {
	candidates := []string{filepath.Join("fonts", relPath)}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "fonts", relPath))
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "fonts", relPath))
	}
	return firstExistingFont(candidates...)
}

func isConsolaFontPath(fontPath string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(fontPath)), "consola")
}

func resolveLabelFontFamily(fontFamily string) string {
	switch strings.ToLower(strings.TrimSpace(fontFamily)) {
	case "segoe":
		return firstExistingFont(`C:\Windows\Fonts\segoeui.ttf`, linuxSansFont, linuxFallbackFont)
	case "tahoma":
		return firstExistingFont(`C:\Windows\Fonts\tahoma.ttf`, linuxSansFont, linuxFallbackFont)
	case "calibri":
		return firstExistingFont(`C:\Windows\Fonts\calibri.ttf`, linuxSansFont, linuxFallbackFont)
	case "consola":
		return firstExistingFont(
			resolveBundledFont("consola/CONSOLA.TTF"),
			resolveBundledFont("consola/consola.ttf"),
			`C:\Windows\Fonts\consola.ttf`,
			// Consolas yo'q bo'lsa (Ubuntu) — unga o'xshash ochiq shrift (OFL)
			resolveBundledFont("inconsolata/Inconsolata-Regular.ttf"),
			linuxMonoFont,
		)
	case "arial":
		return firstExistingFont(`C:\Windows\Fonts\arial.ttf`, linuxSansFont, linuxFallbackFont)
	default:
		return firstExistingFont(`C:\Windows\Fonts\arial.ttf`, linuxSansFont, linuxFallbackFont)
	}
}

func labelElementFontPath(fontFamily string) string {
	if path := resolveLabelFontFamily(fontFamily); path != "" {
		return path
	}
	return findWindowsFont()
}

func findWindowsFont() string {
	cachedFontOnce.Do(func() {
		candidates := []string{
			`C:\Windows\Fonts\arial.ttf`,
			`C:\Windows\Fonts\segoeui.ttf`,
			`C:\Windows\Fonts\tahoma.ttf`,
			linuxSansFont,
			linuxFallbackFont,
		}
		for _, path := range candidates {
			if _, err := os.Stat(path); err == nil {
				cachedFontPath = path
				return
			}
		}
	})
	return cachedFontPath
}

func resolveLabelFontPath(fontPath, fontWeight string) string {
	if isConsolaFontPath(fontPath) {
		dir := filepath.Dir(fontPath)
		if fontWeight == "bold" {
			if bold := firstExistingFont(
				filepath.Join(dir, "CONSOLAB.TTF"),
				filepath.Join(dir, "consolab.ttf"),
				resolveBundledFont("consola/CONSOLAB.TTF"),
			); bold != "" {
				return bold
			}
		}
		return fontPath
	}
	if fontWeight == "bold" {
		// Liberation va DejaVu shriftlarida qalin variant nomi boshqacha tuziladi
		stem := strings.TrimSuffix(strings.TrimSuffix(fontPath, ".ttf"), "-Regular")
		if bold := firstExistingFont(stem + "-Bold.ttf"); bold != "" {
			return bold
		}
		dir := filepath.Dir(fontPath)
		base := strings.TrimSuffix(filepath.Base(fontPath), filepath.Ext(fontPath))
		for _, boldName := range []string{base + "bd.ttf", base + "b.ttf", "arialbd.ttf"} {
			candidate := filepath.Join(dir, boldName)
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
		}
	}
	return fontPath
}

func textLinesFitHeight(face font.Face, fontHeight float64, lines []string, maxH, lineSpacing float64) bool {
	_, textH := measureLabelLines(face, fontHeight, lines, lineSpacing)
	return textH <= maxH
}

const labelTextMinScaleX = 0.15

func drawTextInBox(dc *gg.Context, fc *labelFontCache, text string, x, y, w, h float64, dpi int, fontPath string, fontSize float64, fontWeight, align string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if fontSize <= 0 {
		fontSize = 10
	}

	pad := mmToDots(0.3, dpi)
	if pad*2 >= h {
		pad = h * 0.05
	}
	if pad*2 >= w {
		pad = w * 0.05
	}
	maxW := w - 2*pad
	maxH := h - 2*pad
	if maxW <= 0 {
		maxW = w
		pad = 0
	}
	if maxH <= 0 {
		maxH = h
		pad = 0
	}

	lines := strings.Split(text, "\n")
	const lineSpacing = 1.2

	resolvedPath := cachedResolveLabelFontPath(fontPath, fontWeight)

	// Shrink for height only; width overflow is handled by horizontal squeeze below
	// so glyph height stays closer to the requested font size.
	for size := fontSize; size >= 4; size -= 0.5 {
		pixelSize := size * float64(dpi) / 72.0
		face, err := fc.face(resolvedPath, pixelSize)
		if err != nil {
			return err
		}
		if textLinesFitHeight(face, labelFontHeight(pixelSize), lines, maxH, lineSpacing) {
			fontSize = size
			break
		}
	}

	// Prefer keeping scaleX >= ~0.35 by shrinking font a bit more when the line
	// is extremely wide; still fall through to exact width squeeze afterward.
	for size := fontSize; size >= 4; size -= 0.5 {
		pixelSize := size * float64(dpi) / 72.0
		face, err := fc.face(resolvedPath, pixelSize)
		if err != nil {
			return err
		}
		textW, _ := measureLabelLines(face, labelFontHeight(pixelSize), lines, lineSpacing)
		if textW <= 0 || textW <= maxW/labelTextMinScaleX {
			fontSize = size
			break
		}
		fontSize = size
	}

	pixelSize := fontSize * float64(dpi) / 72.0
	face, err := fc.face(resolvedPath, pixelSize)
	if err != nil {
		return err
	}
	dc.SetFontFace(face)
	fontH := labelFontHeight(pixelSize)

	textW, totalH := measureLabelLines(face, fontH, lines, lineSpacing)
	blockTop := y + (h-totalH)/2

	scaleX := 1.0
	if textW > maxW && textW > 0 {
		scaleX = maxW / textW
	}

	dc.SetColor(color.Black)

	var ax, xPos float64
	switch align {
	case "center":
		ax = 0.5
		xPos = x + w/2
	case "right":
		ax = 1
		xPos = x + w - pad
	default:
		ax = 0
		xPos = x + pad
	}

	// gg.DrawString only transforms the baseline origin — glyph advances ignore
	// Scale — so width squeeze is done by rasterizing each line then scaling the bitmap.
	for i, line := range lines {
		lineY := blockTop + fontH/2 + float64(i)*fontH*lineSpacing
		lineW := measureLabelLineWidth(face, line)
		baselineY := lineY + 0.5*fontH
		if scaleX >= 1 || lineW <= 0 {
			dc.DrawString(line, xPos-ax*lineW, baselineY)
			continue
		}
		if err := drawScaledLabelLine(dc, face, line, lineW, fontH, xPos, baselineY, ax, scaleX); err != nil {
			return err
		}
	}
	return nil
}

// drawScaledLabelLine renders one line into a temporary image and draws it with
// horizontal scale so long text fits the box width while keeping glyph height.
func drawScaledLabelLine(dc *gg.Context, face font.Face, line string, lineW, fontH, xPos, baselineY, ax, scaleX float64) error {
	const padPx = 2.0
	tw := int(math.Ceil(lineW + padPx*2))
	// Extra vertical room for ascenders/descenders around the baseline.
	th := int(math.Ceil(fontH*2 + padPx*2))
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	tmp := gg.NewContext(tw, th)
	tmp.SetFontFace(face)
	tmp.SetColor(color.Black)
	baseInTmp := fontH + padPx
	tmp.DrawString(line, padPx, baseInTmp)

	dc.Push()
	dc.Translate(xPos, baselineY-baseInTmp)
	dc.Scale(scaleX, 1)
	dc.DrawImage(tmp.Image(), int(math.Round(-ax*lineW-padPx)), 0)
	dc.Pop()
	return nil
}

func drawLabelElement(dc *gg.Context, fc *labelFontCache, el labelElement, data map[string]any, dpi int) error {
	fontPath := cachedLabelElementFontPath(el.FontFamily)
	if fontPath == "" {
		return errors.New("sistema shrifti topilmadi")
	}
	x := mmToDots(el.X, dpi)
	y := mmToDots(el.Y, dpi)
	w := mmToDots(el.Width, dpi)
	h := mmToDots(el.Height, dpi)
	if w <= 0 {
		w = mmToDots(10, dpi)
	}
	if h <= 0 {
		h = mmToDots(5, dpi)
	}

	rot := normalizeElementRotationDeg(el.RotationDeg)
	if rot != 0 {
		dc.Push()
		dc.Translate(x+w/2, y+h/2)
		dc.Rotate(gg.Radians(float64(rot)))
		x, y = -w/2, -h/2
		defer dc.Pop()
	}

	switch el.Type {
	case "text":
		text := resolveLabelElementText(data, el)
		if text == "" {
			return nil
		}
		fontSize := el.FontSize
		if fontSize <= 0 {
			fontSize = 10
		}
		return drawTextInBox(dc, fc, text, x, y, w, h, dpi, fontPath, fontSize, el.FontWeight, el.Align)
	case "line":
		stroke := mmToDots(el.StrokeWidth, dpi)
		if stroke <= 0 {
			stroke = mmToDots(0.3, dpi)
		}
		dc.SetColor(color.Black)
		if strings.EqualFold(strings.TrimSpace(el.Orientation), "vertical") {
			dc.DrawRectangle(x+w/2-stroke/2, y, stroke, h)
		} else {
			dc.DrawRectangle(x, y+h/2-stroke/2, w, stroke)
		}
		dc.Fill()
	case "rect":
		stroke := mmToDots(el.StrokeWidth, dpi)
		if stroke <= 0 {
			stroke = mmToDots(0.3, dpi)
		}
		if fill, ok := parseHexColor(el.FillColor); ok {
			dc.SetColor(fill)
			dc.DrawRectangle(x+stroke/2, y+stroke/2, w-stroke, h-stroke)
			dc.Fill()
		}
		dc.SetColor(color.Black)
		dc.SetLineWidth(stroke)
		dc.DrawRectangle(x+stroke/2, y+stroke/2, w-stroke, h-stroke)
		dc.Stroke()
	case "table":
		return drawTable(dc, fc, el, data, x, y, w, h, dpi, fontPath)
	case "barcode":
		value := resolveLabelElementText(data, el)
		if value == "" {
			return fmt.Errorf("barcode qiymati bo'sh (element %s)", el.ID)
		}
		bc, err := encodeBarcode(value, el.Format, int(w), int(h))
		if err != nil {
			return fmt.Errorf("barcode yaratilmadi (%s): %w", el.ID, err)
		}
		dc.DrawImage(bc, int(math.Round(x)), int(math.Round(y)))
	case "datamatrix":
		value := resolveLabelElementText(data, el)
		if value == "" {
			return fmt.Errorf("datamatrix qiymati bo'sh (element %s)", el.ID)
		}
		bc, err := datamatrix.Encode(value)
		if err != nil {
			return fmt.Errorf("datamatrix yaratilmadi (%s): %w", el.ID, err)
		}
		scaled, err := barcode.Scale(bc, int(w), int(h))
		if err != nil {
			return fmt.Errorf("datamatrix scale (%s): %w", el.ID, err)
		}
		dc.DrawImage(scaled, int(math.Round(x)), int(math.Round(y)))
	case "qrcode":
		value := resolveLabelElementText(data, el)
		if value == "" {
			return fmt.Errorf("qrcode qiymati bo'sh (element %s)", el.ID)
		}
		bc, err := qr.Encode(value, qr.M, qr.Auto)
		if err != nil {
			return fmt.Errorf("qrcode yaratilmadi (%s): %w", el.ID, err)
		}
		scaled, err := barcode.Scale(bc, int(w), int(h))
		if err != nil {
			return fmt.Errorf("qrcode scale (%s): %w", el.ID, err)
		}
		dc.DrawImage(scaled, int(math.Round(x)), int(math.Round(y)))
	case "image":
		imageSrc := resolveLabelImageSource(data, el)
		if imageSrc == "" {
			// Optional images (e.g. missing brand logo) are skipped.
			return nil
		}
		img, loadedFrom, err := loadLabelImage(imageSrc)
		if err != nil {
			// Missing/deleted upload assets must not block the whole label job.
			return nil
		}
		if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
			return nil
		}
		_ = loadedFrom
		dc.Push()
		dc.Translate(x, y)
		sx := w / float64(img.Bounds().Dx())
		sy := h / float64(img.Bounds().Dy())
		dc.Scale(sx, sy)
		dc.DrawImage(img, 0, 0)
		dc.Pop()
	}
	return nil
}

func drawTable(dc *gg.Context, fc *labelFontCache, el labelElement, data map[string]any, x, y, w, h float64, dpi int, fontPath string) error {
	rows := el.Rows
	if rows < 1 {
		rows = 2
	}
	cols := el.Cols
	if cols < 1 {
		cols = 3
	}

	stroke := mmToDots(el.StrokeWidth, dpi)
	if stroke <= 0 {
		stroke = mmToDots(0.3, dpi)
	}
	stroke = math.Max(1, math.Round(stroke))

	colWidths := tableColumnWidthsDots(el.ColWidths, cols, w)
	rowHeights := distributePixelHeights(int(math.Round(h)), rows)
	defaultFont := el.FontSize
	if defaultFont <= 0 {
		defaultFont = 8
	}

	cx := x
	for col := 0; col < cols; col++ {
		cellW := colWidths[col]
		cy := y
		for row := 0; row < rows; row++ {
			cellH := float64(rowHeights[row])
			idx := row*cols + col
			var cell labelTableCell
			if idx < len(el.Cells) {
				cell = el.Cells[idx]
			}

			if fill, ok := parseHexColor(cell.FillColor); ok {
				dc.SetColor(fill)
				fillRectPx(dc, cx+stroke/2, cy+stroke/2, cellW-stroke, cellH-stroke)
			}

			text := resolveTableCellText(data, cell, el.DateFormat)
			if strings.TrimSpace(text) != "" {
				fontSize := cell.FontSize
				if fontSize <= 0 {
					fontSize = defaultFont
				}
				cellFontFamily := cell.FontFamily
				if strings.TrimSpace(cellFontFamily) == "" {
					cellFontFamily = el.FontFamily
				}
				cellFontPath := cachedLabelElementFontPath(cellFontFamily)
				if cellFontPath == "" {
					cellFontPath = fontPath
				}
				align := cell.Align
				if align == "" {
					align = "center"
				}
				if err := drawTextInBox(
					dc, fc, text,
					cx+stroke/2, cy+stroke/2, cellW-stroke, cellH-stroke,
					dpi, cellFontPath, fontSize, cell.FontWeight, align,
				); err != nil {
					return err
				}
			}
			cy += cellH
		}
		cx += cellW
	}

	dc.SetColor(color.Black)
	lineX := math.Round(x)
	topY := math.Round(y)
	bottomY := topY + float64(sumInts(rowHeights))
	for col := 0; col <= cols; col++ {
		fillRectPx(dc, lineX-stroke/2, topY, stroke, bottomY-topY)
		if col < cols {
			lineX += colWidths[col]
		}
	}
	lineY := topY
	for row := 0; row <= rows; row++ {
		fillRectPx(dc, math.Round(x), lineY-stroke/2, w, stroke)
		if row < rows {
			lineY += float64(rowHeights[row])
		}
	}

	return nil
}

func distributePixelHeights(totalPx, rows int) []int {
	if rows < 1 {
		return nil
	}
	if totalPx < rows {
		totalPx = rows
	}
	base := totalPx / rows
	rem := totalPx % rows
	out := make([]int, rows)
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}

func sumInts(values []int) int {
	sum := 0
	for _, v := range values {
		sum += v
	}
	return sum
}

func fillRectPx(dc *gg.Context, x, y, w, h float64) {
	if w <= 0 || h <= 0 {
		return
	}
	dc.DrawRectangle(math.Round(x), math.Round(y), math.Max(1, math.Round(w)), math.Max(1, math.Round(h)))
	dc.Fill()
}

func tableColumnWidthsDots(colWidthsMM []float64, cols int, totalWDots float64) []float64 {
	if cols < 1 {
		return nil
	}
	if len(colWidthsMM) != cols {
		equal := totalWDots / float64(cols)
		out := make([]float64, cols)
		for i := range out {
			out[i] = equal
		}
		return out
	}
	sumMm := 0.0
	for _, cw := range colWidthsMM {
		sumMm += cw
	}
	if sumMm <= 0 {
		equal := totalWDots / float64(cols)
		out := make([]float64, cols)
		for i := range out {
			out[i] = equal
		}
		return out
	}
	out := make([]float64, cols)
	acc := 0.0
	for i := 0; i < cols-1; i++ {
		out[i] = totalWDots * (colWidthsMM[i] / sumMm)
		acc += out[i]
	}
	out[cols-1] = totalWDots - acc
	return out
}

func encodeBarcode(value, format string, width, height int) (image.Image, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	tryFormats := []string{format}
	if format != "code128" {
		tryFormats = append(tryFormats, "code128")
	}
	if format != "ean13" && format != "ean" {
		tryFormats = append(tryFormats, "ean13")
	}

	var lastErr error
	for _, f := range tryFormats {
		var bc barcode.Barcode
		var err error
		switch f {
		case "code128":
			bc, err = code128.Encode(value)
		default:
			bc, err = ean.Encode(value)
		}
		if err != nil {
			lastErr = err
			continue
		}
		scaled, err := barcode.Scale(bc, width, height)
		if err != nil {
			lastErr = err
			continue
		}
		return scaled, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("shtrix kod yaratib bo'lmadi")
}

func parseHexColor(raw string) (color.Color, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "#"))
	if len(s) != 6 {
		return nil, false
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return nil, false
	}
	return color.RGBA{R: r, G: g, B: b, A: 255}, true
}

// UploadDir yuklangan rasmlar (logo) papkasi; src "/uploads/labels/<fayl>" ko'rinishida keladi.
var UploadDir = filepath.Join("uploads", "labels")

func resolveLabelImagePath(src string) []string {
	base := filepath.Base(filepath.Clean(strings.TrimPrefix(src, "/")))
	if base == "." || base == string(filepath.Separator) {
		return nil
	}
	return []string{filepath.Join(UploadDir, base)}
}

func loadLabelImage(src string) (image.Image, string, error) {
	for _, path := range resolveLabelImagePath(src) {
		if strings.Contains(path, "..") {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		img, err := gg.LoadImage(path)
		if err == nil {
			return img, path, nil
		}
	}
	return nil, "", fmt.Errorf("rasm topilmadi: %s", src)
}
