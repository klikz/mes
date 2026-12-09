package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type productDTO struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	Index1    string     `json:"index1"`
	Index2    string     `json:"index2"`
	Comment   string     `json:"comment"`
	DeletedAt *time.Time `json:"deleted_at"`
	CreatedAt time.Time  `json:"created_at"`
	HasLabels bool       `json:"has_labels"`
}

const productCols = `p.id, p.name, p.prefix, p.index1, p.index2, p.comment, p.deleted_at, p.created_at,
	EXISTS (SELECT 1 FROM labels l WHERE l.product_id = p.id)`

func scanProduct(row pgx.Row) (productDTO, error) {
	var p productDTO
	err := row.Scan(&p.ID, &p.Name, &p.Prefix, &p.Index1, &p.Index2, &p.Comment, &p.DeletedAt, &p.CreatedAt, &p.HasLabels)
	return p, err
}

func (s *Server) productsList(c *gin.Context) {
	q := "%" + trim(c.Query("q")) + "%"
	limit, offset := 100, 0
	if n, err := strconv.Atoi(c.Query("limit")); err == nil && n > 0 && n <= 1000 {
		limit = n
	}
	if n, err := strconv.Atoi(c.Query("offset")); err == nil && n >= 0 {
		offset = n
	}
	where := "WHERE p.deleted_at IS NULL AND (p.prefix ILIKE $1 OR p.name ILIKE $1)"
	if c.Query("include_deleted") == "1" {
		where = "WHERE (p.prefix ILIKE $1 OR p.name ILIKE $1)"
	}
	ctx := c.Request.Context()
	var total int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM products p `+where, q).Scan(&total); err != nil {
		s.internal(c, err)
		return
	}
	rows, err := s.DB.Query(ctx,
		`SELECT `+productCols+` FROM products p `+where+` ORDER BY (p.deleted_at IS NOT NULL), lower(p.prefix) LIMIT $2 OFFSET $3`,
		q, limit, offset)
	if err != nil {
		s.internal(c, err)
		return
	}
	defer rows.Close()
	items := []productDTO{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			s.internal(c, err)
			return
		}
		items = append(items, p)
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

type productReq struct {
	Name    string `json:"name"`
	Prefix  string `json:"prefix"`
	Index1  string `json:"index1"`
	Index2  string `json:"index2"`
	Comment string `json:"comment"`
}

func validateProductReq(r *productReq) string {
	r.Name = trim(r.Name)
	r.Prefix = trim(r.Prefix)
	r.Index1 = trim(r.Index1)
	r.Index2 = trim(r.Index2)
	r.Comment = trim(r.Comment)
	if r.Name == "" {
		return "Model nomini kiriting"
	}
	if r.Prefix == "" {
		return "Prefiksni kiriting"
	}
	return ""
}

func (s *Server) productCreate(c *gin.Context) {
	var req productReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateProductReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	ctx := c.Request.Context()
	var p productDTO
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO products (name, prefix, index1, index2, comment) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			req.Name, req.Prefix, req.Index1, req.Index2, req.Comment).Scan(&id); err != nil {
			return err
		}
		var err error
		p, err = scanProduct(tx.QueryRow(ctx, `SELECT `+productCols+` FROM products p WHERE p.id = $1`, id))
		if err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "product.create", "product", itoa(id), nil, p)
		return nil
	})
	if err != nil {
		if isUnique(err) {
			fail(c, http.StatusConflict, "Bu nom yoki prefiks band")
			return
		}
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (s *Server) productUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req productReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	if msg := validateProductReq(&req); msg != "" {
		badRequest(c, msg)
		return
	}
	ctx := c.Request.Context()
	var p productDTO
	var notFound, prefixLocked, deleted bool
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		old, err := scanProduct(tx.QueryRow(ctx, `SELECT `+productCols+` FROM products p WHERE p.id = $1 FOR UPDATE OF p`, id))
		if err == pgx.ErrNoRows {
			notFound = true
			return nil
		}
		if err != nil {
			return err
		}
		if old.DeletedAt != nil {
			deleted = true
			return nil
		}
		if req.Prefix != old.Prefix && old.HasLabels {
			prefixLocked = true
			return nil
		}
		if _, err := tx.Exec(ctx,
			`UPDATE products SET name = $2, prefix = $3, index1 = $4, index2 = $5, comment = $6, updated_at = now() WHERE id = $1`,
			id, req.Name, req.Prefix, req.Index1, req.Index2, req.Comment); err != nil {
			return err
		}
		p, err = scanProduct(tx.QueryRow(ctx, `SELECT `+productCols+` FROM products p WHERE p.id = $1`, id))
		if err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "product.update", "product", itoa(id), old, p)
		return nil
	})
	switch {
	case err != nil && isUnique(err):
		fail(c, http.StatusConflict, "Bu nom yoki prefiks band")
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Model topilmadi")
	case deleted:
		fail(c, http.StatusConflict, "O'chirilgan modelni o'zgartirib bo'lmaydi")
	case prefixLocked:
		fail(c, http.StatusConflict, "Birinchi label chop etilgandan keyin prefiksni o'zgartirib bo'lmaydi")
	default:
		c.JSON(http.StatusOK, p)
	}
}

// productDelete yumshoq o'chirish: nom va prefiks oxiriga UUID qo'shiladi (tiklash yo'q).
func (s *Server) productDelete(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	force := c.Query("force") == "1"
	ctx := c.Request.Context()
	var notFound, running, needForce bool
	var futureItems int
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		old, err := scanProduct(tx.QueryRow(ctx, `SELECT `+productCols+` FROM products p WHERE p.id = $1 FOR UPDATE OF p`, id))
		if err == pgx.ErrNoRows || (err == nil && old.DeletedAt != nil) {
			notFound = true
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM runs r JOIN plan_items pi ON pi.id = r.plan_item_id
			               WHERE pi.product_id = $1 AND r.status = 'running')`, id).Scan(&running); err != nil || running {
			return err
		}
		today := s.today().Format("2006-01-02")
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM plan_items pi
			WHERE pi.product_id = $1 AND pi.plan_date >= $2::date
			  AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.plan_item_id = pi.id)`, id, today).Scan(&futureItems); err != nil {
			return err
		}
		if futureItems > 0 && !force {
			needForce = true
			return nil
		}
		if futureItems > 0 {
			if _, err := tx.Exec(ctx, `
				DELETE FROM plan_items pi
				WHERE pi.product_id = $1 AND pi.plan_date >= $2::date
				  AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.plan_item_id = pi.id)`, id, today); err != nil {
				return err
			}
		}
		suffix := "-" + uuid.NewString()
		if _, err := tx.Exec(ctx,
			`UPDATE products SET deleted_at = now(), name = name || $2, prefix = prefix || $2, updated_at = now() WHERE id = $1`,
			id, suffix); err != nil {
			return err
		}
		s.audit(ctx, tx, cur(c).ID, "product.delete", "product", itoa(id), old, gin.H{"removed_plan_items": futureItems})
		return nil
	})
	switch {
	case err != nil:
		s.internal(c, err)
	case notFound:
		fail(c, http.StatusNotFound, "Model topilmadi")
	case running:
		fail(c, http.StatusConflict, "Bu model bo'yicha ishlab chiqarish ketayapti: avval runni tugating")
	case needForce:
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error":       "Modelning kelgusi reja qatorlari bor. O'chirilsa, ular ham olib tashlanadi",
			"needs_force": true,
			"plan_items":  futureItems,
		})
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
