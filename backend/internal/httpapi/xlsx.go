package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const maxUploadBytes = 10 << 20

// sendXLSX Excel faylni yuklab olish sifatida qaytaradi.
func sendXLSX(c *gin.Context, f *excelize.File, name string) {
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	if err := f.Write(c.Writer); err != nil {
		c.Status(500)
	}
}

// openUpload so'rovdagi "file" maydonidan yuklangan .xlsx ni ochadi.
func openUpload(c *gin.Context) (*excelize.File, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		badRequest(c, "Excel faylni tanlang")
		return nil, false
	}
	if fh.Size > maxUploadBytes {
		badRequest(c, "Fayl 10 MB dan katta bo'lmasligi kerak")
		return nil, false
	}
	if !strings.HasSuffix(strings.ToLower(fh.Filename), ".xlsx") {
		badRequest(c, "Faqat .xlsx fayl qabul qilinadi")
		return nil, false
	}
	src, err := fh.Open()
	if err != nil {
		badRequest(c, "Faylni o'qib bo'lmadi")
		return nil, false
	}
	defer src.Close()
	f, err := excelize.OpenReader(src)
	if err != nil {
		badRequest(c, "Fayl Excel (.xlsx) formatida emas")
		return nil, false
	}
	return f, true
}

func colName(col int) string {
	n, _ := excelize.ColumnNumberToName(col)
	return n
}

func cellName(col, row int) string {
	n, _ := excelize.CoordinatesToCellName(col, row)
	return n
}

func boldHeader(f *excelize.File, sheet string, cols int) {
	st, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E2E8F0"}, Pattern: 1}})
	if err != nil {
		return
	}
	_ = f.SetCellStyle(sheet, "A1", cellName(cols, 1), st)
}

func rowStr(row []string, i int) string {
	if i < len(row) {
		return strings.TrimSpace(row[i])
	}
	return ""
}

func fmtRowErr(row int, msg string) string { return fmt.Sprintf("%d-qator: %s", row, msg) }
