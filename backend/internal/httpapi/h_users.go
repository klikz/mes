package httpapi

import (
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/auth"
)

var loginRe = regexp.MustCompile(`^[A-Za-z0-9]+$`)

type userDTO struct {
	ID           int64      `json:"id"`
	Login        string     `json:"login"`
	FirstName    string     `json:"first_name"`
	LastName     string     `json:"last_name"`
	Phone        string     `json:"phone"`
	DisplayName  string     `json:"display_name"`
	IsActive     bool       `json:"is_active"`
	IsSuperadmin bool       `json:"is_superadmin"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	Permissions  []permDTO  `json:"permissions"`
	LineIDs      []int64    `json:"line_ids"`
}

// loadUsers berilgan filtr bo'yicha foydalanuvchilarni huquq va liniyalari bilan yuklaydi.
func (s *Server) loadUsers(c *gin.Context, where string, args ...any) ([]userDTO, error) {
	ctx := c.Request.Context()
	rows, err := s.DB.Query(ctx,
		`SELECT id, login, first_name, last_name, phone, is_active, is_superadmin, last_login_at
		 FROM users `+where+` ORDER BY lower(login)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []userDTO{}
	index := map[int64]int{}
	for rows.Next() {
		var u userDTO
		if err := rows.Scan(&u.ID, &u.Login, &u.FirstName, &u.LastName, &u.Phone, &u.IsActive, &u.IsSuperadmin, &u.LastLoginAt); err != nil {
			return nil, err
		}
		u.DisplayName = displayName(u.FirstName, u.LastName, u.Login)
		u.Permissions = []permDTO{}
		u.LineIDs = []int64{}
		index[u.ID] = len(users)
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return users, nil
	}
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}

	prows, err := s.DB.Query(ctx, `SELECT user_id, permission_key, level FROM user_permissions WHERE user_id = ANY($1) ORDER BY permission_key`, ids)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var uid int64
		var p permDTO
		if err := prows.Scan(&uid, &p.Key, &p.Level); err != nil {
			return nil, err
		}
		users[index[uid]].Permissions = append(users[index[uid]].Permissions, p)
	}

	lrows, err := s.DB.Query(ctx, `SELECT user_id, line_id FROM user_lines WHERE user_id = ANY($1) ORDER BY line_id`, ids)
	if err != nil {
		return nil, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var uid, lid int64
		if err := lrows.Scan(&uid, &lid); err != nil {
			return nil, err
		}
		users[index[uid]].LineIDs = append(users[index[uid]].LineIDs, lid)
	}
	return users, nil
}

func (s *Server) usersList(c *gin.Context) {
	users, err := s.loadUsers(c, "")
	if err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, users)
}

func (s *Server) userGet(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	users, err := s.loadUsers(c, "WHERE id = $1", id)
	if err != nil {
		s.internal(c, err)
		return
	}
	if len(users) == 0 {
		fail(c, http.StatusNotFound, "Foydalanuvchi topilmadi")
		return
	}
	c.JSON(http.StatusOK, users[0])
}

type userReq struct {
	Login       string     `json:"login"`
	Password    string     `json:"password"`
	FirstName   string     `json:"first_name"`
	LastName    string     `json:"last_name"`
	Phone       string     `json:"phone"`
	IsActive    *bool      `json:"is_active"`
	Permissions *[]permDTO `json:"permissions"`
	LineIDs     *[]int64   `json:"line_ids"`
}

// validatePerms huquqlar ro'yxatini tekshiradi va chaqiruvchi bera olmaydigan huquqni rad etadi.
func validatePerms(caller *CurrentUser, perms []permDTO) (string, bool) {
	seen := map[string]bool{}
	for _, p := range perms {
		kind, known := auth.PermissionKind(p.Key)
		if !known {
			return "Noma'lum huquq: " + p.Key, false
		}
		if p.Level != viewLevel && p.Level != manageLevel {
			return "Huquq darajasi noto'g'ri", false
		}
		if kind == "action" && p.Level != manageLevel {
			return "Amal huquqi faqat 'bor/yo'q' bo'ladi: " + p.Key, false
		}
		if seen[p.Key] {
			return "Huquq takrorlangan: " + p.Key, false
		}
		seen[p.Key] = true
		if !caller.Can(p.Key, p.Level) {
			return "O'zingizda yo'q huquqni berib bo'lmaydi: " + p.Key, false
		}
	}
	return "", true
}

func (s *Server) saveUserRelations(ctx pgxTx, userID int64, perms *[]permDTO, lineIDs *[]int64) error {
	if perms != nil {
		if _, err := ctx.tx.Exec(ctx.ctx, `DELETE FROM user_permissions WHERE user_id = $1`, userID); err != nil {
			return err
		}
		for _, p := range *perms {
			if _, err := ctx.tx.Exec(ctx.ctx,
				`INSERT INTO user_permissions (user_id, permission_key, level) VALUES ($1, $2, $3)`,
				userID, p.Key, p.Level); err != nil {
				return err
			}
		}
	}
	if lineIDs != nil {
		if _, err := ctx.tx.Exec(ctx.ctx, `DELETE FROM user_lines WHERE user_id = $1`, userID); err != nil {
			return err
		}
		for _, lid := range *lineIDs {
			if _, err := ctx.tx.Exec(ctx.ctx, `INSERT INTO user_lines (user_id, line_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, lid); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) userCreate(c *gin.Context) {
	var req userReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	req.Login = trim(req.Login)
	if !loginRe.MatchString(req.Login) {
		badRequest(c, "Login faqat lotin harf va raqamlardan iborat bo'lishi kerak")
		return
	}
	if len(req.Password) < auth.MinPasswordLength {
		badRequest(c, "Parol kamida 6 belgi bo'lishi kerak")
		return
	}
	caller := cur(c)
	if req.Permissions != nil {
		if msg, ok := validatePerms(caller, *req.Permissions); !ok {
			fail(c, http.StatusForbidden, msg)
			return
		}
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		s.internal(c, err)
		return
	}
	ctx := c.Request.Context()
	var newID int64
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (login, password_hash, first_name, last_name, phone) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			req.Login, hash, trim(req.FirstName), trim(req.LastName), trim(req.Phone)).Scan(&newID); err != nil {
			return err
		}
		if err := s.saveUserRelations(pgxTx{ctx, tx}, newID, req.Permissions, req.LineIDs); err != nil {
			return err
		}
		s.audit(ctx, tx, caller.ID, "user.create", "user", itoa(newID), nil, gin.H{"login": req.Login})
		return nil
	})
	if err != nil {
		switch {
		case isUnique(err):
			fail(c, http.StatusConflict, "Bu login band")
		case isFK(err):
			badRequest(c, "Liniya topilmadi")
		default:
			s.internal(c, err)
		}
		return
	}
	users, err := s.loadUsers(c, "WHERE id = $1", newID)
	if err != nil || len(users) == 0 {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, users[0])
}

func (s *Server) userUpdate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req userReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	caller := cur(c)
	ctx := c.Request.Context()

	var targetSuper bool
	var oldActive bool
	if err := s.DB.QueryRow(ctx, `SELECT is_superadmin, is_active FROM users WHERE id = $1`, id).Scan(&targetSuper, &oldActive); err != nil {
		if err == pgx.ErrNoRows {
			fail(c, http.StatusNotFound, "Foydalanuvchi topilmadi")
			return
		}
		s.internal(c, err)
		return
	}
	if targetSuper && !caller.IsSuper {
		fail(c, http.StatusForbidden, "Superadmin hisobini faqat superadmin o'zgartira oladi")
		return
	}
	if targetSuper && (req.IsActive != nil && !*req.IsActive) {
		badRequest(c, "Superadminni bloklab bo'lmaydi")
		return
	}
	if id == caller.ID && (req.Permissions != nil || req.LineIDs != nil || (req.IsActive != nil && !*req.IsActive)) {
		fail(c, http.StatusForbidden, "O'z huquqingiz va holatingizni o'zgartira olmaysiz")
		return
	}
	if req.Permissions != nil {
		if msg, ok := validatePerms(caller, *req.Permissions); !ok {
			fail(c, http.StatusForbidden, msg)
			return
		}
	}
	if req.Password != "" && len(req.Password) < auth.MinPasswordLength {
		badRequest(c, "Parol kamida 6 belgi bo'lishi kerak")
		return
	}

	err := s.withTx(ctx, func(tx pgx.Tx) error {
		bump := false
		if req.Password != "" {
			hash, err := auth.HashPassword(req.Password)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, hash); err != nil {
				return err
			}
			bump = true
		}
		if req.IsActive != nil && *req.IsActive != oldActive {
			if _, err := tx.Exec(ctx, `UPDATE users SET is_active = $2 WHERE id = $1`, id, *req.IsActive); err != nil {
				return err
			}
			if !*req.IsActive {
				bump = true
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE users SET first_name = $2, last_name = $3, phone = $4, updated_at = now() WHERE id = $1`,
			id, trim(req.FirstName), trim(req.LastName), trim(req.Phone)); err != nil {
			return err
		}
		if bump {
			if _, err := tx.Exec(ctx, `UPDATE users SET token_version = token_version + 1 WHERE id = $1`, id); err != nil {
				return err
			}
		}
		if err := s.saveUserRelations(pgxTx{ctx, tx}, id, req.Permissions, req.LineIDs); err != nil {
			return err
		}
		s.audit(ctx, tx, caller.ID, "user.update", "user", itoa(id), nil, gin.H{
			"password_changed": req.Password != "", "permissions": req.Permissions, "line_ids": req.LineIDs, "is_active": req.IsActive,
		})
		return nil
	})
	if err != nil {
		if isFK(err) {
			badRequest(c, "Liniya topilmadi")
			return
		}
		s.internal(c, err)
		return
	}
	users, err := s.loadUsers(c, "WHERE id = $1", id)
	if err != nil || len(users) == 0 {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, users[0])
}
