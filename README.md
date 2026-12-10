# Premier Nazorat

Ishlab chiqarishni nazorat qilish tizimi. Reja: [REJA.md](REJA.md). Keyinga qoldirilganlar: [docs/KEYINGA_QOLDIRILGAN.md](docs/KEYINGA_QOLDIRILGAN.md).

- `backend/` Go (Gin, PostgreSQL)
- `web/` React (admin va rahbar)
- `mobile/` Android, Kotlin (operator)
- `docs/` hujjatlar

Ishga tushirish (backend): `.env.example` dan `.env` yarating, keyin `cd backend && go run ./cmd/server`. `mes` bazasi (`DB_NAME`) bo'lmasa, server uni o'zi yaratadi (foydalanuvchida `CREATEDB` huquqi bo'lishi kerak).
