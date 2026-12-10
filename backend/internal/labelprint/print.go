package labelprint

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Job bitta label chop etish topshirig'i.
type Job struct {
	Template    Template
	PrinterName string
	Language    string // tspl | zpl
	Copies      int
	Data        map[string]any
}

// Result chop etish natijasi.
type Result struct {
	SpoolJobID uint32
	Language   string
	RenderMs   int64
	SubmitMs   int64
}

var errSpoolJobBlocked = errors.New("spool job bloklangan")

// printerLocks har bir printer uchun bir vaqtda bitta topshiriq (labellar aralashmasligi uchun).
var printerLocks sync.Map

func lockPrinter(name string) func() {
	v, _ := printerLocks.LoadOrStore(strings.ToLower(strings.TrimSpace(name)), &sync.Mutex{})
	m := v.(*sync.Mutex)
	m.Lock()
	return m.Unlock
}

// resolveEffectivePrintRoute chop etish tilini va density/speed/gap yuborilish-yuborilmasligini belgilaydi.
func resolveEffectivePrintRoute(language, printerName string, usePrinterDefaults, sizeOnly bool) (string, bool) {
	lang := NormalizePrintLanguage(language)
	if IsLabelFileSink(printerName) || !usePrinterDefaults {
		return lang, sizeOnly
	}
	if lang == PrintLanguageTSPL || lang == PrintLanguageZPL {
		return lang, true // "printer sozlamasi": density/speed/gap yuborilmaydi
	}
	return lang, sizeOnly
}

// Render shablonni rasmga chizadi (preview va chop etish bir xil renderer).
func Render(t Template, data map[string]any) (png []byte, err error) {
	return RenderLabelV2PNG(t, data)
}

// PreviewPNG ekranda ko'rsatish uchun (burish hisobga olingan) PNG.
func PreviewPNG(t Template, data map[string]any) ([]byte, error) {
	img, err := RenderLabelV2PNG(t, data)
	if err != nil {
		return nil, err
	}
	if normalizePrintRotationDeg(t.PrintRotationDeg) != 90 {
		return img, nil
	}
	dec, err := decodePNGToImage(img)
	if err != nil {
		return nil, err
	}
	return encodePNG(rotateImage90CW(dec))
}

// Print labelni chizadi, TSPL/ZPL payload yasaydi va spooler (Windows yoki CUPS) orqali yuboradi.
// Xatosiz qaytsa, topshiriq spooler tomonidan qabul qilingan (bloklanmagan) bo'ladi.
func Print(j Job) (Result, error) {
	res := Result{}
	printerName := strings.TrimSpace(j.PrinterName)
	if printerName == "" {
		return res, errors.New("printer nomi bo'sh")
	}
	fileSink := IsLabelFileSink(printerName)
	copies := j.Copies
	if copies < 1 {
		copies = 1
	}
	lang, sizeOnly := resolveEffectivePrintRoute(j.Language, printerName, j.Template.UsePrinterDefaults, j.Template.SizeOnly)
	if lang != PrintLanguageTSPL && lang != PrintLanguageZPL {
		return res, fmt.Errorf("chop etish tili qo'llab-quvvatlanmaydi: %s", lang)
	}
	res.Language = lang

	unlock := lockPrinter(printerName)
	defer unlock()

	if !fileSink {
		if err := PrinterReachable(printerName); err != nil {
			return res, fmt.Errorf("printer tayyor emas: %w", err)
		}
	}

	start := time.Now()
	def, err := parseLabelDefinition(j.Template.Definition)
	if err != nil {
		return res, fmt.Errorf("render: %w", err)
	}
	t := j.Template
	if t.DPI <= 0 {
		t.DPI = 300
	}
	img, err := renderLabelImage(t, def, j.Data)
	if err != nil {
		return res, fmt.Errorf("render: %w", err)
	}
	rotation := normalizePrintRotationDeg(t.PrintRotationDeg)
	settings := RawSettingsFromTemplate(t.Density, t.Speed, t.GapMm, sizeOnly)
	var payload []byte
	if lang == PrintLanguageTSPL {
		payload, err = buildTSPLPayload(t.WidthMm, t.HeightMm, copies, img, rotation, settings)
	} else {
		payload, err = buildZPLPayload(copies, img, int(mmToDots(t.WidthMm, t.DPI)), int(mmToDots(t.HeightMm, t.DPI)), rotation, settings)
	}
	if err != nil {
		return res, fmt.Errorf("payload: %w", err)
	}
	res.RenderMs = time.Since(start).Milliseconds()

	serial, _ := j.Data["serial"].(string)
	if serial == "" {
		serial = "label"
	}
	if fileSink {
		printImg, _ := preparePrintImage(img, rotation)
		if _, err := saveLabelFileSink(printerName, serial, lang, printImg, 0, payload); err != nil {
			return res, fmt.Errorf("file: %w", err)
		}
		return res, nil
	}

	subStart := time.Now()
	// Linux'da LocalPrinterJobs yo'q, shuning uchun bu u yerda hech narsa qilmaydi.
	if n, _ := cancelStuckJobs(printerName); n > 0 {
		_ = n
	}
	id, err := rawPrintWindows(printerName, serial, RawSpoolDatatype(lang), payload)
	if err != nil {
		return res, fmt.Errorf("spool: %w", err)
	}
	res.SpoolJobID = id
	verify := verifySpoolJob
	if runtime.GOOS == "linux" {
		verify = waitCupsJob
	}
	if err := verify(printerName, id); err != nil {
		res.SubmitMs = time.Since(subStart).Milliseconds()
		return res, fmt.Errorf("spool: %w", err)
	}
	res.SubmitMs = time.Since(subStart).Milliseconds()
	return res, nil
}

func isStuckStatus(status string) bool {
	s := strings.ToLower(status)
	for _, k := range []string{"error", "offline", "paperout", "paper out", "userintervention", "user intervention", "blocked", "paused"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// verifySpoolJob yuborilgan topshiriqni id bo'yicha tekshiradi: navbatdan chiqib ketgan yoki
// ishlayotgan bo'lsa OK; xato/offline/pauza holatida bo'lsa shu topshiriqni bekor qilib xato qaytaradi.
func verifySpoolJob(printerName string, jobID uint32) error {
	if jobID == 0 {
		return nil
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		jobs, err := LocalPrinterJobs(printerName)
		if err != nil {
			return nil // navbatni o'qib bo'lmasa, muvaffaqiyatli yuborishni buzmaymiz
		}
		var found *LocalPrintJob
		for i := range jobs {
			if uint32(jobs[i].ID) == jobID {
				found = &jobs[i]
			}
		}
		if found == nil {
			return nil
		}
		if isStuckStatus(found.JobStatus) {
			_ = cancelPrintJobByIDWin32Safe(printerName, found.ID)
			return fmt.Errorf("%w: job #%d holati=%s (printer pauza/offline/xato yoki material yo'q)", errSpoolJobBlocked, found.ID, found.JobStatus)
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// cancelStuckJobs oldingi urinishlardan qolgan, qotib qolgan eski topshiriqlarni tozalaydi.
func cancelStuckJobs(printerName string) (int, error) {
	jobs, err := LocalPrinterJobs(printerName)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, jb := range jobs {
		if !isStuckStatus(jb.JobStatus) {
			continue
		}
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(jb.SubmittedTime), time.Local); err == nil && time.Since(t) < 20*time.Second {
			continue
		}
		if cancelPrintJobByIDWin32Safe(printerName, jb.ID) == nil {
			n++
		}
	}
	return n, nil
}
