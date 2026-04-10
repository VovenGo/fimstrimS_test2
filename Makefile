APP=fimstrims

.PHONY: run api web test tidy migrate-up

run:
	docker compose up --build

api:
	go run ./cmd/api

web:
	cd web && npm run dev

test:
	go test ./...

tidy:
	go mod tidy

migrate-up:
	docker compose exec postgres psql -U postgres -d fimstrims -f /migrations/0001_init.sql
