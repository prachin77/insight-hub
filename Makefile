.PHONY: up up-local down restart clean build \
       frontend frontend-build frontend-install \
       server proto \
       logs logs-server logs-ai status health \
       profile profile-down \
       test lint help

# ──────────────────────────────────────────────────────────────
#  Default target
# ──────────────────────────────────────────────────────────────
.DEFAULT_GOAL := help

# ──────────────────────────────────────────────────────────────
#  Start / Stop
# ──────────────────────────────────────────────────────────────
up: ## Start backend stack (Go + Redis + Qdrant + AI worker via Groq API)
	docker compose --profile model_api up -d --build
	@echo ""
	@echo "✅ Services started!"
	@echo "   Backend API : http://localhost:6969"
	@echo "   Qdrant UI   : http://localhost:6333/dashboard"
	@echo ""

up-local: ## Start with self-hosted LLM (requires NVIDIA GPU)
	docker compose --profile model_local up -d --build
	@echo ""
	@echo "✅ Services started (local LLM mode)!"
	@echo "   Backend API : http://localhost:6969"
	@echo "   vLLM        : http://localhost:8000"
	@echo "   Qdrant UI   : http://localhost:6333/dashboard"
	@echo ""

down: ## Stop all services gracefully
	docker compose --profile model_api --profile model_local --profile server_profile down
	@echo "✅ All services stopped."

restart: down up ## Restart all services

clean: ## Stop + remove all containers, volumes, and build cache
	docker compose --profile model_api --profile model_local --profile server_profile down -v --remove-orphans
	@echo "✅ Cleaned up all containers and volumes."

build: ## Rebuild all Docker images from scratch (no cache)
	docker compose --profile model_api build --no-cache
	@echo "✅ All images rebuilt."

# ──────────────────────────────────────────────────────────────
#  Frontend
# ──────────────────────────────────────────────────────────────
frontend: ## Start Vite dev server with hot-reload
	npm run dev

frontend-build: ## Build production frontend bundle
	npm run build

frontend-install: ## Install frontend npm dependencies
	npm install

# ──────────────────────────────────────────────────────────────
#  Backend (local, no Docker)
# ──────────────────────────────────────────────────────────────
server: ## Run Go backend locally (no Docker)
	cd Backend && go run .

proto: ## Regenerate gRPC protobuf Go files
	cd Backend && mkdir -p proto/pb && \
	protoc \
		--go_out=proto/pb --go_opt=paths=source_relative \
		--go-grpc_out=proto/pb --go-grpc_opt=paths=source_relative \
		-Iproto proto/messaging.proto
	@echo "✅ Protobuf files regenerated."

# ──────────────────────────────────────────────────────────────
#  Observability
# ──────────────────────────────────────────────────────────────
logs: ## Tail logs from all running services
	docker compose --profile model_api logs -f

logs-server: ## Tail logs from Go backend only
	docker compose --profile model_api logs -f server

logs-ai: ## Tail logs from Python AI worker only
	docker compose --profile model_api logs -f ai-ask-api

status: ## Show status of all containers
	docker compose --profile model_api --profile model_local --profile server_profile ps -a

health: ## Hit the backend /health endpoint
	@curl -s http://localhost:6969/health | python -m json.tool 2>/dev/null || \
		curl -s http://localhost:6969/health || \
		echo "❌ Backend is not reachable."

# ──────────────────────────────────────────────────────────────
#  Profiling
# ──────────────────────────────────────────────────────────────
profile: ## Start with pprof profiling + flamegraph UI (port 8081)
	docker compose --profile server_profile up -d --build
	@echo ""
	@echo "✅ Profiling services started!"
	@echo "   Backend (pprof) : http://localhost:6969/debug/pprof/"
	@echo "   Flamegraph UI   : http://localhost:8081"
	@echo ""

profile-down: ## Stop profiling services
	docker compose --profile server_profile down
	@echo "✅ Profiling services stopped."

# ──────────────────────────────────────────────────────────────
#  Testing & Linting
# ──────────────────────────────────────────────────────────────
test: ## Run frontend tests
	npm run test

lint: ## Run frontend linter
	npm run lint

# ──────────────────────────────────────────────────────────────
#  Help
# ──────────────────────────────────────────────────────────────
help: ## Show this help message
	@echo ""
	@echo "  Inkwell — Available Commands"
	@echo "  ────────────────────────────────────────"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'
	@echo ""
