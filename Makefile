-include .env
export

.PHONY: db-up db-down psql migrate migrate-status migrate-downn

db-up:
	podman compose up -d

db-down:
	podman compose down

psql:
	podman compose exec db psql -U app content_manager

migrate:
	goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-status:
	goose -dir migrations postgres "$(DATABASE_URL)" status

migrate-down:
	goose -dir migrations postgres "$(DATABASE_URL)" down
