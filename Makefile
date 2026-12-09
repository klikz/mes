.PHONY: build buildWin run dev ui-dev install-dev

build:
	cd backend && go build -v -o ../server.exe ./cmd/server
	cd web && npm run build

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

.DEFAULT_GOAL := dev
