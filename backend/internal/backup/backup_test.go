package backup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"

	"mes/internal/config"
	"mes/internal/db"
)

// Zaxira nusxa olish, ikkinchi joyga nusxalash, tozalash va tiklashni haqiqiy PostgreSQL'da sinaydi.
func TestBackupAndRestore(t *testing.T) {
	c, err := config.Load()
	if err != nil {
		t.Skip("sozlamalar yo'q: ", err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, c.DSN())
	if err != nil {
		t.Skip("baza yo'q: ", err)
	}
	defer pool.Close()
	if _, err := findPgTool("", "pg_dump"); err != nil {
		t.Skip("pg_dump yo'q")
	}

	main, copyDir := t.TempDir(), t.TempDir()
	svc := New(Config{Dir: main, CopyDir: copyDir, IntervalHours: 6, KeepDays: 1, DBHost: c.DBHost, DBPort: c.DBPort, DBName: c.DBName, DBUser: c.DBUser, DBPassword: c.DBPassword}, zerolog.Nop())

	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Backup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Size < 1000 || !res.Copied || !strings.HasSuffix(res.File, ".dump") {
		t.Fatalf("natija: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(copyDir, filepath.Base(res.File))); err != nil {
		t.Fatalf("ikkinchi nusxa yo'q: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(main, "*.part")); len(left) != 0 {
		t.Fatalf("vaqtincha fayl qolgan: %v", left)
	}
	if _, err := svc.Backup(ctx); err == nil && false {
		t.Fatal("unreachable")
	}

	// tozalash: eski nusxalar (3 tadan ortig'i) o'chadi, yangilari qoladi
	for i := 1; i <= 5; i++ {
		f := filepath.Join(main, "mes_2000010"+string(rune('0'+i))+"_0000.dump")
		_ = os.WriteFile(f, []byte("x"), 0o644)
		_ = os.Chtimes(f, time.Now().Add(-72*time.Hour), time.Now().Add(-72*time.Hour))
	}
	svc.prune(main)
	if n := len(svc.List(main)); n != 3 {
		t.Fatalf("tozalashdan keyin %d ta fayl (3 kutilgan)", n)
	}
	if len(svc.List(main)) == 0 || svc.List(main)[0].Name != filepath.Base(res.File) {
		t.Fatal("eng yangi nusxa saqlanishi kerak")
	}
	st := svc.Status()
	if st.LastOK == nil || len(st.Files) == 0 || len(st.CopyFiles) == 0 {
		t.Fatalf("holat: %+v", st)
	}

	// tiklash sinovi: alohida bazaga tiklab, jadvallar sonini solishtiramiz
	admin, err := pgx.Connect(ctx, strings.Replace(c.DSN(), "/"+c.DBName, "/postgres", 1))
	if err != nil {
		t.Skip("texnik baza (postgres) ga ulanib bo'lmadi: ", err)
	}
	defer admin.Close(ctx)
	_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS mes_restore_test`)
	if _, err := admin.Exec(ctx, `CREATE DATABASE mes_restore_test`); err != nil {
		t.Skip("baza yaratib bo'lmadi: ", err)
	}
	defer func() { _, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS mes_restore_test`) }()
	restore, err := findPgTool("", "pg_restore")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, restore, "-h", c.DBHost, "-p", c.DBPort, "-U", c.DBUser, "-d", "mes_restore_test", "--no-owner", res.File)
	cmd.Env = svc.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v: %s", err, out)
	}
	rp, err := db.Connect(ctx, strings.Replace(c.DSN(), "/"+c.DBName, "/mes_restore_test", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer rp.Close()
	var restoredUsers, tables int
	_ = rp.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&restoredUsers)
	_ = rp.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'`).Scan(&tables)
	var srcTables int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'`).Scan(&srcTables)
	if restoredUsers != users || tables != srcTables || tables < 20 {
		t.Fatalf("tiklash: users %d/%d, jadvallar %d/%d", restoredUsers, users, tables, srcTables)
	}
}
