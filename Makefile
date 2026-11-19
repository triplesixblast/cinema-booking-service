SHELL := /bin/bash
.DEFAULT_GOAL := help

BACKEND := backend
WEB     := frontend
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

REDOCLY_VERSION ?= 2.72.0
REDOCLY = docker run --rm --user $(shell id -u):$(shell id -g) \
	-v $(CURDIR)/$(BACKEND):/spec:z -w /spec \
	redocly/cli:$(REDOCLY_VERSION)

# переменные из .env, но заданные в командной строке важнее
LOAD_ENV = saved="$$(export -p)"; set -a; [ -f .env ] && . ./.env; set +a; eval "$$saved"

# с SELinux (Fedora) ryuk, который убирает контейнеры тестов, без privileged не видит docker.sock
INTEGRATION = cd $(BACKEND) && TESTCONTAINERS_RYUK_CONTAINER_PRIVILEGED=true go test -tags integration

.PHONY: help up up-obs app-up app-logs app-down down reset logs run build migrate migrate-down migrate-status seed sqlc test test-integration bench cover lint openapi-lint fmt docker-build web-install web web-types web-lint web-build

help: ## список команд
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-17s\033[0m %s\n", $$1, $$2}'

up: ## поднять Postgres и Redis
	docker compose up -d --wait

up-obs: ## поднять Prometheus (localhost:9090) и Grafana (localhost:3000), бэкенд — через make run
	docker compose --profile observability up -d --wait

# без профилей compose не трогает контейнеры из них
PROFILES = --profile app --profile observability

# для правок с мгновенным обновлением вместо app-up: make up-obs, make run и make web
app-up: ## весь сервис в Docker: сайт на localhost:5173, Grafana на :3000, Prometheus на :9090
	docker compose $(PROFILES) up -d --build --wait
	@echo "  сайт      http://localhost:5173"
	@echo "  API       http://localhost:8080/docs — документация и все маршруты /api/v1"
	@echo "  графики   http://localhost:3000 (Grafana), http://localhost:9090 (Prometheus)"
	@echo "логи: make app-logs, остановить: make app-down"

app-logs: ## логи бэкенда и фронтенда
	docker compose --profile app logs -f backend web

app-down: down ## то же, что make down

down: ## остановить все контейнеры, данные сохраняются
	docker compose $(PROFILES) down

reset: ## пересоздать Postgres и Redis с нуля, данные Postgres, Redis и Prometheus удаляются
	docker compose $(PROFILES) down -v
	docker compose up -d --wait

logs: ## логи контейнеров
	docker compose $(PROFILES) logs -f

# HTTP_ADDR=:8081 make run
run: build ## собрать и запустить бэкенд локально с настройками из .env
	@$(LOAD_ENV); exec ./$(BACKEND)/bin/server

build: ## собрать бинарники server и migrate в backend/binbuild: make app-up запускает весь сервис в docker compose — бэкенд с миграциями и тестовыми данными, nginx с фронтендом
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

test-integration: ## интеграционные тесты на Postgres и Redis в контейнерах, нужен Docker
	$(INTEGRATION) -race -count=1 ./internal/integration/...

bench: ## бенчмарк блокировки мест на настоящем Redis, нужен Docker
	$(INTEGRATION) -run '^$$' -bench LockSeats -benchmem ./internal/integration/...

cover: ## покрытие тестами
	cd $(BACKEND) && go test -count=1 -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

lint: ## golangci-lint
	$(GOLANGCI) run ./...

fmt: ## отформатировать код: gofumpt и goimports
	$(GOLANGCI) fmt ./...

openapi-lint: ## проверить спецификацию OpenAPI
	$(REDOCLY) lint --config openapi/redocly.yaml openapi/openapi.yaml

docker-build: ## собрать Docker-образ бэкенда
	docker build -t $(IMAGE) $(BACKEND)

web-install: ## поставить зависимости фронтенда
	cd $(WEB) && npm ci

# BACKEND_URL=http://localhost:8081 make web
web: ## фронтенд на localhost:5173, запросы к /api уходят на бэкенд из make run
	cd $(WEB) && npm run dev

web-types: ## сгенерировать типы API фронтенда из спецификации OpenAPI
	cd $(WEB) && npm run gen:api

web-lint: ## eslint и проверка типов фронтенда
	cd $(WEB) && npm run lint

web-build: ## собрать фронтенд в frontend/dist
	cd $(WEB) && npm run build
