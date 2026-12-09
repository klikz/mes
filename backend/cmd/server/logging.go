package main

import (
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"
	"gopkg.in/natefinch/lumberjack.v2"
)

// newLogger log faylga (aylantiriladi: 20 MB, 10 ta eski fayl, 30 kun) va konsolda ishlasa konsolga ham yozadi.
func newLogger(dir string, console bool) zerolog.Logger {
	var writers []io.Writer
	if console {
		writers = append(writers, zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: "2006-01-02 15:04:05"})
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			writers = append(writers, &lumberjack.Logger{Filename: filepath.Join(dir, "mes.log"), MaxSize: 20, MaxBackups: 10, MaxAge: 30, Compress: true})
		}
	}
	if len(writers) == 0 {
		writers = append(writers, io.Discard)
	}
	return zerolog.New(io.MultiWriter(writers...)).With().Timestamp().Logger()
}

// writeStartupError sozlamalar o'qilmaganda (log papkasi noma'lum) xatoni exe yonidagi faylga yozadi.
func writeStartupError(err error) {
	exe, e := os.Executable()
	if e != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(filepath.Dir(exe), "startup-error.txt"), []byte(time.Now().Format("2006-01-02 15:04:05")+" "+err.Error()+"\n"), 0o644)
}
