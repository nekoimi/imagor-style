.PHONY: run run-server run-gateway build build-backend test lint swagger migrate-up migrate-down tool-user-create docker-build docker-up docker-down deploy deploy-update deploy-backup dev-up dev-down clean web-install web-dev web-build web-lint web-test

# Run the server
run: run-server

run-server:
	go run cmd/server/main.go --config config/config.dev.yaml

run-gateway:
	go run ./cmd/gateway --config config/config.gateway.yaml

# Build
build: build-backend web-build

build-backend:
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/server cmd/server/main.go
	go build -o bin/migrate ./cmd/migrate
	go build -o bin/tool ./cmd/tool
	go build -o bin/version cmd/version/main.go

# Frontend (React + Vite)
web-install:
	pnpm --dir web install --frozen-lockfile

web-dev:
	pnpm --dir web dev

web-build:
	pnpm --dir web build

web-lint:
	pnpm --dir web lint

web-test:
	pnpm --dir web test

# Test
test:
	go test ./...

# Lint (requires golangci-lint in PATH: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest)
lint:
	golangci-lint run ./...

# Swagger
swagger:
	swag init -g cmd/server/main.go -o docs

# Migrate (uses the project's embedded migrate command)
migrate-up:
	go run ./cmd/migrate --config config/config.dev.yaml up

migrate-down:
	go run ./cmd/migrate --config config/config.dev.yaml down

tool-user-create:
	go run ./cmd/tool user create --config config/config.dev.yaml --username "$${APP_USER_USERNAME}" --email "$${APP_USER_EMAIL}" --password "$${APP_USER_PASSWORD}"

# Docker
docker-build:
	docker compose --profile full build

docker-up:
	docker compose --profile full up -d

docker-down:
	docker compose down

# Development database
deploy:
	bash scripts/deploy.sh up

deploy-update:
	bash scripts/deploy.sh update

deploy-backup:
	bash scripts/deploy.sh backup

dev-up:
	docker compose up -d

dev-down:
	docker compose down

# Clean
clean:
	rm -rf bin/
