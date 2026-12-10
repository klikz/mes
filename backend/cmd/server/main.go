package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	_ "time/tzdata"

	"mes/internal/auth"
	"mes/internal/backup"
	"mes/internal/config"
	"mes/internal/db"
	"mes/internal/httpapi"
)

// version qurish vaqtida beriladi: go build -ldflags "-X main.version=..."
var version = "dev"

func main() {
	cmd := "run"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "version":
		fmt.Println("MES server", version)
		return
	case "install", "uninstall", "start", "stop", "status":
		if err := serviceCommand(cmd, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "Xato:", err)
			os.Exit(1)
		}
		return
	case "help", "-h", "--help":
		fmt.Println(usage)
		return
	}
	if isWindowsService() {
		chdirToExe()
		runService()
		return
	}
	if cmd == "debug" { // xizmat mantig'ini konsolda sinash (Ctrl+C = to'xtatish)
		chdirToExe()
		runServiceDebug()
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, true); err != nil {
		fmt.Fprintln(os.Stderr, "Xato:", err)
		os.Exit(1)
	}
}

const usage = `MES server

Ishlatish:
  server.exe              konsolda ishga tushirish (Ctrl+C - to'xtatish)
  server.exe install      Windows xizmati sifatida o'rnatish (administrator huquqi kerak)
                          -user .\Admin -pass ...   xizmat akkaunti (standart: LocalSystem)
  server.exe uninstall    xizmatni o'chirish
  server.exe start|stop   xizmatni ishga tushirish / to'xtatish
  server.exe status       xizmat holati
  server.exe debug        xizmat rejimini konsolda sinash
  server.exe version      versiya`

// chdirToExe xizmat sifatida ishlaganda ish papkasi System32 bo'ladi: .env, web, fonts, uploads, logs yonidagi papkadan olinadi.
func chdirToExe() {
	if exe, err := os.Executable(); err == nil {
		_ = os.Chdir(filepath.Dir(exe))
	}
}

// connectWithRetry PostgreSQL hali ishga tushmagan bo'lsa (server endi yoqilgan), 3 daqiqagacha kutadi.
func connectWithRetry(ctx context.Context, cfg *config.Config, log zerolog.Logger) (*pgxpool.Pool, error) {
	deadline := time.Now().Add(3 * time.Minute)
	for {
		created, err := db.EnsureDatabase(ctx, cfg.DSN())
		if created {
			log.Info().Str("baza", cfg.DBName).Msg("baza yo'q edi, yangisi yaratildi")
		}
		if err == nil {
			var pool *pgxpool.Pool
			if pool, err = db.ConnectN(ctx, cfg.DSN(), int32(cfg.DBMaxConns)); err == nil {
				return pool, nil
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, err
		}
		log.Warn().Err(err).Msg("baza hali tayyor emas, qayta uriniladi")
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// run serverni ishga tushiradi va ctx bekor bo'lguncha ishlaydi; so'ng chiroyli to'xtatadi.
func run(ctx context.Context, console bool) error {
	cfg, err := config.Load()
	if err != nil {
		writeStartupError(err)
		return err
	}
	log := newLogger(cfg.LogDir, console)
	loc, err := time.LoadLocation(cfg.TZ)
	if err != nil {
		return fmt.Errorf("vaqt zonasi %q: %w", cfg.TZ, err)
	}
	time.Local = loc
	log.Info().Str("versiya", version).Str("tz", cfg.TZ).Msg("MES server ishga tushmoqda")

	pool, err := connectWithRetry(ctx, cfg, log)
	if err != nil {
		return fmt.Errorf("baza: %w", err)
	}
	defer pool.Close()

	applied, err := db.Migrate(ctx, pool)
	if err != nil {
		return fmt.Errorf("migratsiya: %w", err)
	}
	for _, name := range applied {
		log.Info().Str("migratsiya", name).Msg("qo'llandi")
	}
	if err := ensureSuperadmin(ctx, pool, cfg); err != nil {
		return fmt.Errorf("superadmin: %w", err)
	}

	srv := httpapi.New(cfg, pool, loc, log)
	srv.Backup = backup.New(backup.Config{
		Dir: cfg.BackupDir, CopyDir: cfg.BackupCopyDir, IntervalHours: cfg.BackupIntervalHours, KeepDays: cfg.BackupKeepDays, PGDumpPath: cfg.PGDumpPath,
		DBHost: cfg.DBHost, DBPort: cfg.DBPort, DBName: cfg.DBName, DBUser: cfg.DBUser, DBPassword: cfg.DBPassword,
	}, log)
	srv.Version = version
	srv.Started = time.Now()
	if n, err := srv.Op.RecoverPending(ctx); err != nil {
		log.Error().Err(err).Msg("pending labellarni tiklash")
	} else if n > 0 {
		log.Warn().Int64("soni", n).Msg("yarim qolgan labellar xato deb belgilandi")
	}
	if err := srv.Op.Recover(ctx, time.Now().In(loc)); err != nil {
		log.Error().Err(err).Msg("tiklash")
	}
	_, _ = pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE created_at < now() - interval '2 days'`)

	// fon ishchilari: biri qulasa ham server ishlashda davom etadi (xato jurnalga yoziladi va qayta ishga tushiriladi)
	supervise(ctx, log, "scheduler", srv.Op.RunScheduler)
	supervise(ctx, log, "jonli panel", srv.Hub.Run)
	supervise(ctx, log, "telegram", srv.Tg.Run)
	supervise(ctx, log, "zaxira nusxa", srv.Backup.Run)

	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info().Str("addr", httpSrv.Addr).Msg("server ishga tushdi")
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errc <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errc:
		return fmt.Errorf("http server: %w", err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	log.Info().Msg("server to'xtatildi")
	return nil
}

// supervise fon ishchisini ishga tushiradi; panic bo'lsa jurnalga yozib, 5 soniyadan keyin qayta ishga tushiradi.
func supervise(ctx context.Context, log zerolog.Logger, name string, fn func(context.Context)) {
	go func() {
		for ctx.Err() == nil {
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Error().Interface("panic", r).Str("ishchi", name).Msg("fon ishchisi qulab tushdi, qayta ishga tushiriladi")
					}
				}()
				fn(ctx)
			}()
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
}

type dbExecer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// ensureSuperadmin .env dagi login/parol bilan superadminni yaratadi yoki parolini yangilaydi.
func ensureSuperadmin(ctx context.Context, pool dbExecer, cfg *config.Config) error {
	var id int64
	var hash string
	err := pool.QueryRow(ctx, `SELECT id, password_hash FROM users WHERE lower(login) = lower($1)`, cfg.SuperadminLogin).Scan(&id, &hash)
	if err == nil {
		if !auth.CheckPassword(hash, cfg.SuperadminPassword) {
			newHash, err := auth.HashPassword(cfg.SuperadminPassword)
			if err != nil {
				return err
			}
			_, err = pool.Exec(ctx, `UPDATE users SET password_hash = $2, token_version = token_version + 1, is_superadmin = TRUE, is_active = TRUE WHERE id = $1`, id, newHash)
			return err
		}
		_, err = pool.Exec(ctx, `UPDATE users SET is_superadmin = TRUE, is_active = TRUE WHERE id = $1`, id)
		return err
	}
	newHash, err := auth.HashPassword(cfg.SuperadminPassword)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx,
		`INSERT INTO users (login, password_hash, first_name, is_superadmin) VALUES ($1, $2, 'Administrator', TRUE)`,
		cfg.SuperadminLogin, newHash)
	return err
}
