.PHONY: run build migrate-up migrate-down migrate-version bootstrap seed-dev seed-directory-demo

run:
	go run .

build:
	go build -o bin/server .

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

migrate-version:
	go run ./cmd/migrate version

bootstrap:
	go run ./cmd/bootstrap

seed-dev:
	go run ./cmd/seed-dev

seed-directory-demo:
	go run ./cmd/seed-directory-demo
