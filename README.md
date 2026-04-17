[![Review Assignment Due Date](https://classroom.github.com/assets/deadline-readme-button-22041afd0340ce965d47ae6ef1cefeee28c7c493a6346c4f15d667ab976d596c.svg)](https://classroom.github.com/a/uvnTmvcw)

# Сервис бронирования переговорок

HTTP API для управления переговорками, расписаниями, слотами и бронями. Условие задания — [TASK.md](TASK.md), контракт — [api.yaml](api.yaml).

## Стек

- Go 1.22
- PostgreSQL 16
- [chi](https://github.com/go-chi/chi) (роутинг), [pgx](https://github.com/jackc/pgx) (БД), JWT (HS256)

## Быстрый старт (Docker Compose)

```bash
docker compose up --build
```

Сервис: `http://localhost:8080`. База проброшена на хост `localhost:15432` (см. `docker-compose.yaml`).

Проверка живости: `GET /` → `200`, `GET /_info` → `200`.

## Переменные окружения

| Переменная | Описание | Пример |
|------------|----------|--------|
| `DATABASE_URL` | Строка подключения PostgreSQL | `postgresql://app:app@localhost:15432/rooms?sslmode=disable` |
| `JWT_SECRET` | Секрет подписи JWT | см. `.env.example` |
| `SLOT_NAMESPACE_UUID` | Namespace UUID (v5) для детерминированных `slotId` | UUID из `.env.example` |
| `CONFERENCE_MOCK_MODE` | Режим мока внешней «конференции»: `ok`, `unavailable`, `timeout`, `invalid`, `slow` | `ok` |
| `HTTP_ADDR` | Адрес прослушивания | `:8080` |

Шаблон: скопируйте `.env.example` в `.env` и при необходимости поправьте значения. Файл `.env` в репозиторий не коммитится.

## Локальная разработка без полного compose

1. Поднять только БД: `make db-up` или `docker compose up db -d`.
2. Указать `DATABASE_URL` (как в `.env.example`, порт **15432**).
3. Запуск с hot-reload: `make dev` (нужен установленный Go).

Альтернатива: `make dev-docker` — приложение в контейнере с монтированием кода.

## Сборка и запуск бинарника

```bash
make build
./bin/server
```

Требуется `DATABASE_URL` и миграции применяются при старте (встроенный SQL).

## Тесты

Юнит-тесты (без БД):

```bash
make test
# или
go test -cover ./...
```

Интеграционные сценарии (HTTP + реальная БД), сборка `integration`:

```bash
export DATABASE_URL='postgresql://app:app@127.0.0.1:15432/rooms?sslmode=disable'
make db-up
make test-integration
```

Тесты пропускаются, если не задан `DATABASE_URL`. Сценарий: создание переговорки и расписания (admin) → список слотов → бронь (user) → отмена брони (включая повторную идемпотентную отмену).

Проверка покрытия:

```bash
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
```

## Линтер

Конфигурация: [.golangci.yml](.golangci.yml). Запуск (нужен установленный [golangci-lint](https://golangci-lint.run/)):

```bash
golangci-lint run ./...
```

## Архитектура (кратко)

- **`cmd/server`** — точка входа: конфиг, пул БД, миграции, wiring зависимостей.
- **`internal/httpserver`** — HTTP: роутинг, middleware JWT (`Authorization: Bearer <token>`), обработчики по областям (`auth_*`, `room_*`, `booking_*`), DTO запросов в `dto.go`.
- **`internal/service`** — бизнес-логика бронирования (`BookingService`) и слотов (`SlotService`); опциональная интеграция с «конференцией» через интерфейс `ConferenceClient`, реализация-заглушка — `ConferenceMock`.
- **`internal/store`** — доступ к PostgreSQL (репозиторий).
- **`internal/domain`** — расчёт окон слотов по расписанию.

Часть эндпоинтов вызывает `Store` из handlers (списки, отмена и т.д.); создание брони централизовано в `BookingService` (транзакция, блокировка слота, конфликты).

## Авторизация

- Тестовый вход: `POST /dummyLogin` с телом `{"role":"admin"|"user"}` — выдаётся JWT с фиксированными `user_id` для стабильных сценариев.
- Опционально: `POST /register`, `POST /login` — пользователи в таблице `app_users`, пароли хранятся как **bcrypt**-хеши.
- Защищённые маршруты ожидают заголовок **`Authorization: Bearer <jwt>`**.

## Миграции

Схема накатывается из встроенного `internal/store/migrations/001_init.sql` при старте приложения. Для эволюции схемы в проде обычно выносят отдельные версии и инструмент миграций (например, `golang-migrate`); текущее решение — один начальный скрипт для простоты деплоя.

## Проверка в GitHub Classroom

В [`.github/workflows/classroom.yml`](.github/workflows/classroom.yml) поднимается `docker compose`, затем внешний e2e-раннер. Подробности — [INSTRUCTIONS.md](INSTRUCTIONS.md).
