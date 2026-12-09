package labelprint

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"sync"
	"time"
)

var (
	cachedFontOnce sync.Once
	cachedFontPath string
)

const (
	labelTodayBinding  = "today"
	labelNowBinding    = "now"
	labelNowDateFormat = "YYYY-MM-DD HH24:MI"
)

// resolveDerivedBinding hisoblanadigan o'zgaruvchilar (sana/vaqt); qolganlari ma'lumotlar xaritasidan olinadi.
func resolveDerivedBinding(_ map[string]any, binding, dateFormat string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(binding)) {
	case labelTodayBinding:
		return formatLabelDate(time.Now(), dateFormat), true
	case labelNowBinding:
		return formatLabelDate(time.Now(), labelNowDateFormat), true
	}
	return "", false
}

// PrintData chop etiladigan label uchun o'zgaruvchilar.
type PrintData struct {
	Serial       string
	ProductName  string
	Prefix       string
	Index1       string
	Index2       string
	Comment      string
	Shift        string
	LineName     string
	OperatorName string
	PlanNo       string
}

// Map renderer kutadigan ichma-ich xaritaga aylantiradi.
func (d PrintData) Map() map[string]any {
	return map[string]any{
		"serial": d.Serial,
		"shift":  d.Shift,
		"product": map[string]any{
			"name": d.ProductName, "prefix": d.Prefix, "index1": d.Index1, "index2": d.Index2, "comment": d.Comment,
		},
		"line":     map[string]any{"name": d.LineName},
		"operator": map[string]any{"name": d.OperatorName},
		"plan":     map[string]any{"no": d.PlanNo},
	}
}

// SampleData test chop etish va preview uchun namuna ma'lumot.
func SampleData() PrintData {
	return PrintData{
		Serial: "ABDAR00001K", ProductName: "Namuna model", Prefix: "AB", Index1: "IDX-1", Index2: "IDX-2",
		Comment: "izoh", Shift: "1-smena", LineName: "1-liniya", OperatorName: "Operator", PlanNo: "1",
	}
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
