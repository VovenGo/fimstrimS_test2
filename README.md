# fimstrims

`fimstrims` — приватные временные комнаты для совместного просмотра, аудио-чата, веб-камер и демонстрации экрана.

## Статус MVP
- Комнаты до `10` участников.
- Host handover по порядку входа.
- Эфемерная модель: состояние комнаты и чата живёт только во время сессии.
- Realtime через `WebSocket` (presence/control/chat/signaling).
- Media через `WebRTC` + `TURN` (coturn).
- Локальный микшер громкости участников `0..200%` (дефолт `100%`).
- Загрузка изображений в чат через presigned upload (`MinIO/S3-compatible`).

## Архитектура
- Backend: Go (`cmd/api`) + REST + WS.
- Presence/Resume: Redis (`resume_token` с TTL и одноразовой валидацией).
- Media-plane: Pion/WebRTC SFU orchestration.
- Optional persistence: PostgreSQL (отключено по умолчанию в MVP).

## API (high-level)
- `POST /api/v1/rooms`
- `POST /api/v1/rooms/join`
- `POST /api/v1/rooms/{code}/leave`
- `POST /api/v1/rooms/{code}/close`
- `GET /api/v1/rooms/{code}/invite`
- `GET /api/v1/rooms/{code}/state`
- `GET /api/v1/rooms/{code}/password` (только участник комнаты)
- `POST /api/v1/uploads/presign`
- `GET /ws?token=...`

### WS resume contract
- После подключения сервер отправляет `server.welcome` с `resume_token`.
- Для возобновления клиент шлёт `client.resume` с `last_seq` и `resume_token`.
- Сервер отвечает `room.resume.accepted` или `room.resume.rejected`.

## Быстрый старт
1. Скопируйте `.env.example` в `.env`.
2. Запустите `docker compose up --build`.
3. (Опционально) примените миграцию: `make migrate-up`.
4. Откройте `http://localhost:5173`.

## Ключевые env
- `SERVICE_PASSWORD_HASH` или `SERVICE_PASSWORD_RAW`.
- `ENABLE_PERSISTENCE=false` — дефолтный полностью ephemeral режим.
- `ROOM_DISCONNECT_GRACE_SECONDS=90`.
- `ALLOWED_ORIGIN=http://localhost:5173`.

## Тестирование
- Backend unit: `go test ./...`
- Soak smoke: `.github/workflows/soak-smoke.yml`

## CI/CD
- GitHub Actions: backend test/build + frontend build.
- Frontend pipeline использует `npm install` (без обязательного lockfile).
