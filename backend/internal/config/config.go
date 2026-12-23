package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string

	JWTSecret              string
	SuperadminLogin        string
	SuperadminPassword     string
	MobileSettingsPassword string
	TelegramBotToken       string
	TelegramAPIURL         string // sinov uchun almashtiriladi; odatda https://api.telegram.org

	Port                    string
	TZ                      string
	DashboardRefreshSeconds int
	PrintBatchMax           int
	OrgName                 string

	DBMaxConns          int
	LogDir              string // log fayllari papkasi (xizmat sifatida ishlaganda ham)
	BackupDir           string
	BackupCopyDir       string // ikkinchi nusxa: boshqa disk yoki tarmoq papkasi (bo'sh bo'lsa, ogohlantirish beriladi)
	BackupIntervalHours int
	BackupKeepDays      int
	PGDumpPath          string

	// Yuz tanish (mobil avtorizatsiya va liniya qabul qilishi)
	FaceServiceURL     string  // Python face-service manzili
	FaceMatchThreshold float64 // 1:N moslik chegarasi (kosinus o'xshashligi, 0-1)
	FaceMaxImages      int     // foydalanuvchi uchun saqlanadigan maksimal rasm soni
	FaceDir            string  // yuz rasmlari saqlanadigan papka
}

// Load .env faylini joriy papkadan yuqoriga qarab qidiradi va sozlamalarni o'qiydi.
func Load() (*Config, error) {
	loadDotEnv()

	c := &Config{
		DBHost:                 get("DB_HOST", "localhost"),
		DBPort:                 get("DB_PORT", "5432"),
		DBName:                 get("DB_NAME", "mes"),
		DBUser:                 get("DB_USER", ""),
		DBPassword:             get("DB_PASSWORD", ""),
		JWTSecret:              get("JWT_SECRET", ""),
		SuperadminLogin:        get("SUPERADMIN_LOGIN", ""),
		SuperadminPassword:     get("SUPERADMIN_PASSWORD", ""),
		MobileSettingsPassword: get("MOBILE_SETTINGS_PASSWORD", ""),
		TelegramBotToken:       get("TELEGRAM_BOT_TOKEN", ""),
		TelegramAPIURL:         get("TELEGRAM_API_URL", "https://api.telegram.org"),
		Port:                   get("PORT", "8080"),
		TZ:                     get("TZ", "Asia/Tashkent"),
		OrgName:                get("ORG_NAME", "Premier"),
	}
	c.DashboardRefreshSeconds = getInt("DASHBOARD_REFRESH_SECONDS", 5)
	c.PrintBatchMax = getInt("PRINT_BATCH_MAX", 50)
	c.DBMaxConns = getInt("DB_MAX_CONNS", 40)
	c.LogDir = get("LOG_DIR", "logs")
	c.BackupDir = get("BACKUP_DIR", "backups")
	c.BackupCopyDir = get("BACKUP_COPY_DIR", "")
	c.BackupIntervalHours = getInt("BACKUP_INTERVAL_HOURS", 6)
	c.BackupKeepDays = getInt("BACKUP_KEEP_DAYS", 14)
	c.PGDumpPath = get("PG_DUMP_PATH", "")
	c.FaceServiceURL = get("FACE_SERVICE_URL", "http://127.0.0.1:8090")
	c.FaceMatchThreshold = getFloat("FACE_MATCH_THRESHOLD", 0.40)
	c.FaceMaxImages = getInt("FACE_MAX_IMAGES", 5)
	c.FaceDir = get("FACE_DIR", "data/faces")

	var missing []string
	if c.DBUser == "" {
		missing = append(missing, "DB_USER")
	}
	if len(c.JWTSecret) < 16 {
		missing = append(missing, "JWT_SECRET (kamida 16 belgi)")
	}
	if c.SuperadminLogin == "" {
		missing = append(missing, "SUPERADMIN_LOGIN")
	}
	if c.SuperadminPassword == "" {
		missing = append(missing, "SUPERADMIN_PASSWORD")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf(".env da quyidagi sozlamalar yetishmaydi: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

func (c *Config) DSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     c.DBHost + ":" + c.DBPort,
		Path:     c.DBName,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

func loadDotEnv() {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for i := 0; i < 4; i++ {
		path := filepath.Join(dir, ".env")
		if _, err := os.Stat(path); err == nil {
			_ = godotenv.Load(path)
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func getFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n <= 0 || n >= 1 {
		return def
	}
	return n
}
