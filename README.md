# fimstrims

`fimstrims` — приватные временные комнаты для совместного просмотра, голосового общения, веб-камер и чата.

## Что уже реализовано (Stage 1 baseline)
- Create/Join flow с полями: имя, пароль комнаты, пароль сервиса.
- Комнаты до 10 участников, host handover по порядку входа.
- WebSocket realtime: presence, чат-события, media/signaling relay, heartbeat/ping-pong.
- Grace disconnect: кратковременный обрыв WS не выкидывает сразу из комнаты.
- WebRTC transport на клиенте (mesh + TURN fallback через coturn).
- Screen share start/stop/restart, webcam, voice chat, переключение микрофона через `replaceTrack`.
- Чат: текст + фото/скрины через presigned upload (MinIO/S3-compatible).
- Локальный микшер громкости пользователей: `0%..200%`, по умолчанию `100%`.

## Архитектура
- Backend: Go (`cmd/api`) + REST + WS.
- Storage: PostgreSQL (основные сущности), Redis (presence/resume), MinIO (вложения чата).
- Realtime: gorilla/websocket + event envelopes.
- Media: WebRTC (browser peers), signaling оркестрируется Go backend.
- NAT traversal: coturn.

## Сущности
- `guests`, `rooms`, `room_members`, `host_sessions`
- `messages`, `message_attachments`, `room_events`

## API (high-level)
- `POST /api/v1/rooms`
- `POST /api/v1/rooms/join`
- `POST /api/v1/rooms/{code}/leave`
- `POST /api/v1/rooms/{code}/close`
- `GET /api/v1/rooms/{code}/invite`
- `GET /api/v1/rooms/{code}/state`
- `POST /api/v1/uploads/presign`
- `GET /ws?token=...`

## Быстрый старт
1. Скопируйте `.env.example` в `.env`.
2. Запустите `docker compose up --build`.
3. Примените миграцию: `make migrate-up`.
4. Откройте `http://localhost:5173`.

## Пароль сервиса (MVP)
`7F!mS#2026::Aq9vLx@3tR$uK8nP2zD5hM1wY^cJ4bG`

## Ограничения текущего baseline
- В Stage 1 реализован WebRTC mesh (для pet/MVP), а не полноценный server-side SFU forwarding.
- Для production-уровня при росте нагрузки следующий шаг: вынести media plane в отдельный Pion SFU layer и добавить более глубокие soak-тесты 5+ часов под packet-loss профилями.

## Тестирование
- Unit: `go test ./...`
- E2E smoke: 2-3 вкладки браузера + разные устройства mic/cam/screen.

## CI/CD
- GitHub Actions: lint/test/build backend + build frontend.
- Docker images можно публиковать в Docker Hub через workflow release/tag.
