package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// EnsureDatabase DSN'dagi baza mavjud bo'lmasa, uni yaratadi. Yangi yaratilgan bo'lsa true qaytaradi.
// Yaratish uchun foydalanuvchida CREATEDB huquqi bo'lishi kerak.
func EnsureDatabase(ctx context.Context, dsn string) (bool, error) {
	cc, err := pgx.ParseConfig(dsn)
	if err != nil {
		return false, fmt.Errorf("baza sozlamalari: %w", err)
	}
	conn, err := pgx.ConnectConfig(ctx, cc)
	if err == nil {
		return false, conn.Close(ctx)
	}
	if !hasCode(err, "3D000") { // invalid_catalog_name: baza yo'q
		return false, fmt.Errorf("bazaga ulanish: %w", err)
	}

	name := cc.Database
	admin := cc.Copy()
	admin.Database = "postgres" // CREATE DATABASE uchun xizmat bazasiga ulanamiz
	conn, err = pgx.ConnectConfig(ctx, admin)
	if err != nil {
		return false, fmt.Errorf("%q bazasini yaratish uchun ulanish: %w", name, err)
	}
	defer conn.Close(ctx)

	// template0 + UTF8: server standart kodlashi boshqa bo'lsa ham (masalan, Windows'da WIN1251) matnlar to'g'ri saqlanadi.
	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" ENCODING 'UTF8' TEMPLATE template0")
	if hasCode(err, "42P04") { // duplicate_database: boshqa jarayon allaqachon yaratgan
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%q bazasini yaratish: %w", name, err)
	}
	return true, nil
}

func hasCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
