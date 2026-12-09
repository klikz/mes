// Package backup PostgreSQL bazasining avtomatik zaxira nusxasi (REJA.md 14.3): pg_dump, ikkinchi joyga nusxa,
// eski nusxalarni tozalash va holatni kuzatish. UPS yo'qligi uchun nusxa tez-tez (standart: har 6 soatda) olinadi.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

type Config struct {
	Dir           string
	CopyDir       string
	IntervalHours int
	KeepDays      int
	PGDumpPath    string
	DBHost        string
	DBPort        string
	DBName        string
	DBUser        string
	DBPassword    string
}

type Result struct {
	File     string    `json:"file"`
	Size     int64     `json:"size"`
	Started  time.Time `json:"started"`
	Duration float64   `json:"duration_seconds"`
	Copied   bool      `json:"copied"`
	Error    string    `json:"error,omitempty"`
}

type Service struct {
	Cfg Config
	Log zerolog.Logger

	mu      sync.Mutex
	running bool
	last    *Result
	lastOK  *Result
}

func New(cfg Config, log zerolog.Logger) *Service {
	if cfg.IntervalHours <= 0 {
		cfg.IntervalHours = 6
	}
	if cfg.KeepDays <= 0 {
		cfg.KeepDays = 14
	}
	return &Service{Cfg: cfg, Log: log}
}

const prefix = "mes_"
const ext = ".dump"

// findPgTool pg_dump / pg_restore yo'lini topadi.
func findPgTool(explicit, name string) (string, error) {
	exe := name
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if explicit != "" {
		dir := explicit
		if st, err := os.Stat(explicit); err == nil && !st.IsDir() {
			dir = filepath.Dir(explicit)
		}
		if p := filepath.Join(dir, exe); fileExists(p) {
			return p, nil
		}
	}
	if p, err := exec.LookPath(exe); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		matches, _ := filepath.Glob(`C:\Program Files\PostgreSQL\*\bin\` + exe)
		sort.Strings(matches)
		if len(matches) > 0 {
			return matches[len(matches)-1], nil // eng yangi versiya
		}
	}
	return "", fmt.Errorf("%s topilmadi: PG_DUMP_PATH ni .env da ko'rsating", exe)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func (s *Service) env() []string {
	return append(os.Environ(), "PGPASSWORD="+s.Cfg.DBPassword)
}

// Backup hozir bitta nusxa oladi: vaqtincha faylga yozadi, to'liqligini tekshiradi, keyin nomini o'zgartiradi,
// ikkinchi joyga nusxalaydi va eskilarini o'chiradi.
func (s *Service) Backup(ctx context.Context) (res Result, err error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return Result{}, errors.New("zaxira nusxa olish allaqachon ketmoqda")
	}
	s.running = true
	s.mu.Unlock()
	res.Started = time.Now()
	defer func() {
		res.Duration = time.Since(res.Started).Seconds()
		if err != nil {
			res.Error = err.Error()
		}
		s.mu.Lock()
		s.running = false
		r := res
		s.last = &r
		if err == nil {
			s.lastOK = &r
		}
		s.mu.Unlock()
	}()

	dump, err := findPgTool(s.Cfg.PGDumpPath, "pg_dump")
	if err != nil {
		return res, err
	}
	if err = os.MkdirAll(s.Cfg.Dir, 0o755); err != nil {
		return res, fmt.Errorf("zaxira papkasi yaratilmadi: %w", err)
	}
	name := prefix + res.Started.Format("20060102_1504") + ext
	final := filepath.Join(s.Cfg.Dir, name)
	tmp := final + ".part"
	cmd := exec.CommandContext(ctx, dump, "-h", s.Cfg.DBHost, "-p", s.Cfg.DBPort, "-U", s.Cfg.DBUser, "-d", s.Cfg.DBName, "-Fc", "-f", tmp)
	cmd.Env = s.env()
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		_ = os.Remove(tmp)
		return res, fmt.Errorf("pg_dump: %v: %s", runErr, strings.TrimSpace(string(out)))
	}
	if err = s.verify(ctx, tmp); err != nil {
		_ = os.Remove(tmp)
		return res, err
	}
	if err = os.Rename(tmp, final); err != nil {
		return res, err
	}
	st, _ := os.Stat(final)
	res.File, res.Size = final, st.Size()

	if s.Cfg.CopyDir != "" {
		if cerr := copyFile(final, filepath.Join(s.Cfg.CopyDir, name)); cerr != nil {
			// asosiy nusxa bor; ikkinchisi muvaffaqiyatsiz bo'lsa xato deb ko'rsatamiz (diskka yetib bormagan bo'lishi mumkin)
			err = fmt.Errorf("ikkinchi joyga nusxalanmadi: %w", cerr)
			return res, err
		}
		res.Copied = true
	}
	s.prune(s.Cfg.Dir)
	if s.Cfg.CopyDir != "" {
		s.prune(s.Cfg.CopyDir)
	}
	return res, nil
}

// verify pg_restore --list bilan fayl to'liq va o'qiladigan ekanini tekshiradi.
func (s *Service) verify(ctx context.Context, file string) error {
	restore, err := findPgTool(s.Cfg.PGDumpPath, "pg_restore")
	if err != nil {
		return nil // tekshirib bo'lmasa ham nusxa saqlanadi
	}
	out, err := exec.CommandContext(ctx, restore, "--list", file).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TABLE DATA") {
		return fmt.Errorf("zaxira fayli to'liq emas: %v", err)
	}
	return nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// prune KeepDays dan eski nusxalarni o'chiradi (kamida oxirgi 3 tasini qoldiradi).
func (s *Service) prune(dir string) {
	files := s.List(dir)
	cutoff := time.Now().Add(-time.Duration(s.Cfg.KeepDays) * 24 * time.Hour)
	for i, f := range files { // yangidan eskiga
		if i < 3 {
			continue
		}
		if f.ModTime.Before(cutoff) {
			if err := os.Remove(filepath.Join(dir, f.Name)); err != nil {
				s.Log.Warn().Err(err).Str("fayl", f.Name).Msg("eski zaxira o'chirilmadi")
			}
		}
	}
}

type File struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modified"`
}

// List papkadagi zaxira fayllari (yangisi birinchi).
func (s *Service) List(dir string) []File {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []File
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) || !strings.HasSuffix(e.Name(), ext) {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, File{e.Name(), info.Size(), info.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out
}

type Status struct {
	Dir        string   `json:"dir"`
	CopyDir    string   `json:"copy_dir"`
	Interval   int      `json:"interval_hours"`
	KeepDays   int      `json:"keep_days"`
	Running    bool     `json:"running"`
	Last       *Result  `json:"last"`
	LastOK     *Result  `json:"last_ok"`
	Files      []File   `json:"files"`
	CopyFiles  []File   `json:"copy_files"`
	Warnings   []string `json:"warnings"`
	NextBackup string   `json:"next_backup,omitempty"`
}

func (s *Service) Status() Status {
	s.mu.Lock()
	st := Status{Dir: s.Cfg.Dir, CopyDir: s.Cfg.CopyDir, Interval: s.Cfg.IntervalHours, KeepDays: s.Cfg.KeepDays, Running: s.running, Last: s.last, LastOK: s.lastOK}
	s.mu.Unlock()
	st.Files = s.List(s.Cfg.Dir)
	if len(st.Files) > 20 {
		st.Files = st.Files[:20]
	}
	if s.Cfg.CopyDir != "" {
		st.CopyFiles = s.List(s.Cfg.CopyDir)
		if len(st.CopyFiles) > 20 {
			st.CopyFiles = st.CopyFiles[:20]
		}
	} else {
		st.Warnings = append(st.Warnings, "Ikkinchi nusxa joyi (BACKUP_COPY_DIR) belgilanmagan: zaxira faqat shu diskda saqlanyapti")
	}
	return st
}

// Run davriy nusxa oladi: ishga tushgach (oxirgi nusxa eskirgan bo'lsa) 2 daqiqadan keyin, so'ng har IntervalHours da.
func (s *Service) Run(ctx context.Context) {
	interval := time.Duration(s.Cfg.IntervalHours) * time.Hour
	wait := 2 * time.Minute
	if files := s.List(s.Cfg.Dir); len(files) > 0 {
		if rest := interval - time.Since(files[0].ModTime); rest > wait {
			wait = rest
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		res, err := s.Backup(ctx)
		if err != nil {
			s.Log.Error().Err(err).Msg("zaxira nusxa olinmadi")
			wait = 15 * time.Minute // muvaffaqiyatsiz bo'lsa tezroq qayta urinadi
			continue
		}
		s.Log.Info().Str("fayl", res.File).Int64("bayt", res.Size).Float64("soniya", res.Duration).Bool("nusxalandi", res.Copied).Msg("zaxira nusxa olindi")
		wait = interval
	}
}
