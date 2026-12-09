package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
)

var productHeaders = []string{"name", "prefix", "index1", "index2", "comment"}

func (s *Server) productsTemplate(c *gin.Context) {
	f := excelize.NewFile()
	sh := "Modellar"
	_ = f.SetSheetName("Sheet1", sh)
	for i, h := range productHeaders {
		_ = f.SetCellValue(sh, cellName(i+1, 1), h)
	}
	boldHeader(f, sh, len(productHeaders))
	_ = f.SetColWidth(sh, "A", "E", 24)
	sendXLSX(c, f, "modellar_shablon.xlsx")
}

func (s *Server) productsExport(c *gin.Context) {
	q := "%" + trim(c.Query("q")) + "%"
	where := "WHERE p.deleted_at IS NULL AND (p.prefix ILIKE $1 OR p.name ILIKE $1)"
	if c.Query("include_deleted") == "1" {
		where = "WHERE (p.prefix ILIKE $1 OR p.name ILIKE $1)"
	}
	rows, err := s.DB.Query(c.Request.Context(),
		`SELECT p.name, p.prefix, p.index1, p.index2, p.comment FROM products p `+where+` ORDER BY (p.deleted_at IS NOT NULL), lower(p.prefix)`, q)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	f := excelize.NewFile()
	sh := "Modellar"
	_ = f.SetSheetName("Sheet1", sh)
	for i, h := range productHeaders {
		_ = f.SetCellValue(sh, cellName(i+1, 1), h)
	}
	boldHeader(f, sh, len(productHeaders))
	r := 2
	for rows.Next() {
		var v [5]string
		if err := rows.Scan(&v[0], &v[1], &v[2], &v[3], &v[4]); err != nil {
			s.internal(c, err)
			return
		}
		for i := range v {
			_ = f.SetCellValue(sh, cellName(i+1, r), v[i])
		}
		r++
	}
	_ = f.SetColWidth(sh, "A", "E", 24)
	sendXLSX(c, f, "modellar.xlsx")
}

type importRow struct {
	Row    int    `json:"row"`
	Action string `json:"action"` // create | update | error
	Prefix string `json:"prefix"`
	Name   string `json:"name"`
	Error  string `json:"error,omitempty"`
}

type importResult struct {
	Rows    []importRow `json:"rows"`
	Created int         `json:"created"`
	Updated int         `json:"updated"`
	Errors  int         `json:"errors"`
	Applied bool        `json:"applied"`
}

// productsImport Excel dan modellarni kiritadi. apply=1 bo'lmasa faqat tekshiradi (hech narsa yozilmaydi).
// Kalit — prefiks: bor bo'lsa yangilanadi (prefiksning o'zi o'zgarmaydi), yo'q bo'lsa yaratiladi.
func (s *Server) productsImport(c *gin.Context) {
	f, ok := openUpload(c)
	if !ok {
		return
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		badRequest(c, "Faylda varaq yo'q")
		return
	}
	data, err := f.GetRows(sheets[0])
	if err != nil || len(data) == 0 {
		badRequest(c, "Fayl bo'sh")
		return
	}
	col := map[string]int{}
	for i, h := range data[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"name", "prefix"} {
		if _, ok := col[need]; !ok {
			badRequest(c, "Birinchi qatorda '"+need+"' ustuni topilmadi")
			return
		}
	}
	if len(data) > 5001 {
		badRequest(c, "Bir yuklashda 5000 tadan ortiq qator bo'lmasligi kerak")
		return
	}
	apply := c.Query("apply") == "1"
	ctx := c.Request.Context()
	res := importResult{Rows: []importRow{}}
	seenPrefix := map[string]int{}
	seenName := map[string]int{}

	tx, err := s.DB.Begin(ctx)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer tx.Rollback(ctx)

	for i := 1; i < len(data); i++ {
		row := data[i]
		get := func(k string) string {
			if idx, ok := col[k]; ok {
				return rowStr(row, idx)
			}
			return ""
		}
		p := productReq{Name: get("name"), Prefix: get("prefix"), Index1: get("index1"), Index2: get("index2"), Comment: get("comment")}
		if p.Name == "" && p.Prefix == "" && p.Index1 == "" && p.Index2 == "" && p.Comment == "" {
			continue
		}
		r := importRow{Row: i + 1, Prefix: p.Prefix, Name: p.Name}
		if msg := validateProductReq(&p); msg != "" {
			r.Action, r.Error = "error", msg
		} else if prev, dup := seenPrefix[strings.ToLower(p.Prefix)]; dup {
			r.Action, r.Error = "error", "Prefiks faylda takrorlangan ("+itoa(int64(prev))+"-qator)"
		} else if prev, dup := seenName[strings.ToLower(p.Name)]; dup {
			r.Action, r.Error = "error", "Nom faylda takrorlangan ("+itoa(int64(prev))+"-qator)"
		} else {
			seenPrefix[strings.ToLower(p.Prefix)] = r.Row
			seenName[strings.ToLower(p.Name)] = r.Row
			sp, err := tx.Begin(ctx)
			if err != nil {
				s.internal(c, err)
				return
			}
			var id int64
			err = sp.QueryRow(ctx, `SELECT id FROM products WHERE lower(prefix) = lower($1) AND deleted_at IS NULL`, p.Prefix).Scan(&id)
			switch {
			case err == nil:
				_, err = sp.Exec(ctx,
					`UPDATE products SET name = $2, index1 = $3, index2 = $4, comment = $5, updated_at = now() WHERE id = $1`,
					id, p.Name, p.Index1, p.Index2, p.Comment)
				r.Action = "update"
			case err == pgx.ErrNoRows:
				_, err = sp.Exec(ctx,
					`INSERT INTO products (name, prefix, index1, index2, comment) VALUES ($1, $2, $3, $4, $5)`,
					p.Name, p.Prefix, p.Index1, p.Index2, p.Comment)
				r.Action = "create"
			}
			if err != nil {
				_ = sp.Rollback(ctx)
				if isUnique(err) {
					r.Action, r.Error = "error", "Bu nom yoki prefiks band"
				} else {
					s.internal(c, err)
					return
				}
			} else if err := sp.Commit(ctx); err != nil {
				s.internal(c, err)
				return
			}
		}
		switch r.Action {
		case "create":
			res.Created++
		case "update":
			res.Updated++
		default:
			res.Errors++
		}
		res.Rows = append(res.Rows, r)
	}

	if apply && res.Errors == 0 && res.Created+res.Updated > 0 {
		s.audit(ctx, tx, cur(c).ID, "product.import", "product", "", nil, gin.H{"created": res.Created, "updated": res.Updated})
		if err := tx.Commit(ctx); err != nil {
			s.internal(c, err)
			return
		}
		res.Applied = true
	}
	c.JSON(http.StatusOK, res)
}
