SHELL := /bin/bash
.DEFAULT_GOAL := help

BACKEND := backend
IMAGE   ?= cinema-backend:dev

GOLANGCI_VERSION ?= v2.14.0
GOLANGCI = docker run --rm --user $(shell id -u):$(shell id -g) \
	-v $(CURDIR)/$(BACKEND):/app:z -w /app \
	-e HOME=/tmp -e GOFLAGS=-modcacherw \
	-e GOCACHE=/app/.cache/go-build -e GOMODCACHE=/app/.cache/mod \
	-e GOLANGCI_LINT_CACHE=/app/.cache/golangci-lint \
	golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint

SQLC_VERSION ?= 1.31.1
SQLC = docker run --rm --user $(shell id -u):$(shell id -g) \
	-v $(CURDIR)/$(BACKEND):/src:z -w /src -e HOME=/tmp \
	sqlc/sqlc:$(SQLC_VERSION)

# переменные из .env, но заданные в командной строке важнее
LOAD_ENV = saved="$$(export -p)"; set -a; [ -f .env ] && . ./.env; set +a; eval "$$saved"

.PHONY: help up down reset logs run build migrate migrate-down migrate-status seed sqlc test cover lint fmt docker-build

help: ## список команд
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

up: ## поднять Postgres и Redis
	docker compose up -d --wait

down: ## остановить окружение
	docker compose down

reset: ## пересоздать окружение с нуля, данные Postgres и Redis удаляются
	docker compose down -v
	docker compose up -d --wait

logs: ## логи контейнеров
	docker compose logs -f

# HTTP_ADDR=:9090 make run
run: build ## собрать и запустить бэкенд локально с настройками из .env
	@$(LOAD_ENV); exec ./$(BACKEND)/bin/server

build: ## собрать бинарники server и migrate в backend/bin
	cd $(BACKEND) && CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/...

migrate: build ## применить миграции
	@$(LOAD_ENV); ./$(BACKEND)/bin/migrate up

migrate-down: build ## откатить последнюю миграцию
	@$(LOAD_ENV); ./$(BACKEND)/bin/migrate down

migrate-status: build ## какие миграции применены
	@$(LOAD_ENV); ./$(BACKEND)/bin/migrate status

seed: build ## загрузить тестовые данные, на заполненной базе ничего не делает
	@$(LOAD_ENV); ./$(BACKEND)/bin/migrate seed

sqlc: ## сгенерировать Go-код из запросов backend/queries
	$(SQLC) generate

test: ## unit-тесты с детектором гонок
	cd $(BACKEND) && go test -race -count=1 ./...

cover: ## покрытие тестами
	cd $(BACKEND) && go test -count=1 -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

lint: ## golangci-lint
	$(GOLANGCI) run ./...

fmt: ## отформатировать код: gofumpt и goimports
	$(GOLANGCI) fmt ./...

docker-build: ## собрать Docker-образ бэкенда
	docker build -t $(IMAGE) $(BACKEND)
