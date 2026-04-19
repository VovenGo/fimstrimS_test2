# fimstrims

`fimstrims` — приватные временные комнаты для совместного просмотра, голосового общения, веб-камер и чата.

## Что умеет
- Комнаты до 10 участников.
- Создание/вход по коду и паролю комнаты.
- Единый пароль сервиса для доступа.
- Текстовый чат + отправка изображений.
- Голос, камера, демонстрация экрана через WebRTC.
- Смена хоста по очереди входа.
- Автозакрытие комнаты, когда все вышли.

## Технологии
- Backend: Go, REST, WebSocket.
- Realtime/media: WebRTC (Pion SFU), coturn.
- Хранилища: PostgreSQL, Redis, MinIO.
- Frontend: React + TypeScript + Vite.
- Инфра: Docker Compose, GitHub Actions.

## Быстрый старт
```bash
cp .env.example .env
docker compose up --build
```

Если нужны миграции вручную:
```bash
make migrate-up
```

Открыть в браузере:
- `http://localhost:5173`

## Основные команды
```bash
go test ./...
go build ./cmd/api
make run
```

## Переменные окружения (важное)
- `SERVICE_PASSWORD_HASH` или `SERVICE_PASSWORD_RAW`
- `JWT_SECRET`
- `POSTGRES_DSN`
- `REDIS_ADDR`
- `MINIO_*`
- `ROOM_DISCONNECT_GRACE_SECONDS`

## Надежность
- Heartbeat и reconnect для WebSocket.
- Resume событий по `seq` после обрыва.
- TURN fallback для сложных сетей.
- Soak-smoke сценарии и метрики (`/api/v1/ops/metrics`).

## Статус
Проект ориентирован на pet-project/портфолио с упором на Go backend и realtime-часть.
