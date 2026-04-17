.PHONY: up down build test seed dev dev-docker

up:
	docker compose up --build -d
	@echo "Образ без монтирования кода: после правок нужен rebuild. Hot-reload: make dev-docker"

down:
	docker compose down

build:
	go build -o bin/server ./cmd/server

test:
	go test -cover ./...

test-integration:
	@if [ -z "$$DATABASE_URL" ]; then echo "Set DATABASE_URL (e.g. postgresql://app:app@127.0.0.1:15432/rooms?sslmode=disable) and ensure DB is up (make db-up)"; exit 1; fi
	go test -tags=integration -count=1 -v ./integration/...

seed:
	@echo "Optional: insert demo data via psql or API (dummyLogin + admin flows)."

# Локально: сначала БД — make db-up (или docker compose up db -d), затем make dev.
# Нужен установленный Go. Air подтягивается через go run.
dev:
	DATABASE_URL=$${DATABASE_URL:-postgresql://app:app@127.0.0.1:15432/rooms?sslmode=disable} \
	HTTP_ADDR=$${HTTP_ADDR:-:8080} \
	go run github.com/air-verse/air@v1.52.3

# То же с hot-reload внутри Docker (код с хоста монтируется в контейнер).
dev-docker:
	docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up --build

db-up:
	docker compose up db -d
