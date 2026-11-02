.PHONY: db-up db-down psql

db-up:
	podman compose up -d

db-down:
	podman compose down

psql:
	podman compose exec db psql -U app content_manager
