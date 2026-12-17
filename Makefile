.PHONY: build buildWin run dev ui-dev install-dev push update stop

# build/ ichiga Ubuntu (linux/amd64) uchun: server, web/dist, migrations/*.sql, fonts, .env
build:
	rm -rf build
	mkdir -p build/web build/migrations
	cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -v -trimpath -ldflags="-s -w" -o ../build/server ./cmd/server
	cd web && npm run build
	cp -r web/dist build/web/dist
	cp backend/internal/db/migrations/*.sql build/migrations/
	cp -r backend/fonts build/fonts
	cp .env.example build/.env.example
	cp .env build/.env

buildWin:
	cd backend && GOOS=windows GOARCH=amd64 go build -v -o ../server.exe ./cmd/server

run:
	cd backend && go run -v ./cmd/server

ui-dev:
	cd web && npm run dev

install-dev:
	cd web && npm install

# Backend (server) + Vite web in one terminal (first time: make install-dev)
dev:
	npm run dev

# Backend va web processlarini to'xtatish
stop:
	node scripts/stop.mjs

# Barcha o'zgarishlarni GitHub'ga yuklash. Xabar: make push m="izoh"
m ?= update $(shell date +"%Y-%m-%d %H:%M")
push:
	git add -A
	@git diff --cached --quiet && echo "Commit uchun o'zgarish yo'q" || git commit -m "$(m)"
	git push

# GitHub'dan yangilarini olish
update:
	git pull --rebase --autostash

.DEFAULT_GOAL := dev
