.PHONY: run build test docker-up docker-down swagger

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./... -v -race

test-unit:
	go test ./internal/... -v -race

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down -v

swagger:
	swag init -g cmd/api/main.go -o docs

tidy:
	go mod tidy
