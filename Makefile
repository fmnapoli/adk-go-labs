# adk-go-labs — atalhos dos labs.
#
#   make setup                     valida Go, clona a referência, checa .env
#   make run-00                    roda o lab 00 no console
#   make run-02 ARGS="web webui api"   roda o lab 02 na Web UI
#   make test / lint
#   make infra-up / infra-down     Qdrant (e pgvector com PROFILE=pgvector)

SHELL := /bin/bash
.DEFAULT_GOAL := help

GO         ?= go
ARGS       ?= console
ADK_VERSION := v2.1.0
REFERENCE  := reference/adk-go

.PHONY: help
help: ## Lista os alvos disponíveis
	@grep -hE '^[a-zA-Z0-9_%-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk -F':.*?## ' '{printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

.PHONY: setup
setup: ## Valida toolchain e credenciais, clona/atualiza o repo de referência
	@echo "→ Go: $$($(GO) version)"
	@$(GO) version | grep -qE 'go1\.(2[6-9]|[3-9][0-9])' \
		|| { echo "ERRO: Go 1.26+ necessário (adk/v2 exige >= 1.26.5)."; exit 1; }
	@if [ ! -d "$(REFERENCE)/.git" ]; then \
		echo "→ clonando google/adk-go em $(REFERENCE)"; \
		git clone --quiet https://github.com/google/adk-go.git $(REFERENCE); \
	fi
	@cd $(REFERENCE) && git fetch --quiet --tags origin && git checkout --quiet $(ADK_VERSION)
	@echo "→ referência em $(ADK_VERSION): $$(cd $(REFERENCE) && git rev-parse --short HEAD)"
	@test -f .env || { echo "AVISO: .env ausente. Rode: cp .env.example .env"; exit 1; }
	@set -a && . ./.env && set +a; \
		if [ -z "$$GOOGLE_API_KEY" ] && [ "$$GOOGLE_GENAI_USE_VERTEXAI" != "true" ]; then \
			echo "ERRO: defina GOOGLE_API_KEY no .env ou GOOGLE_GENAI_USE_VERTEXAI=true"; exit 1; \
		fi
	@echo "→ credenciais OK"
	@$(GO) mod download
	@echo "✓ setup completo"

.PHONY: run-%
run-%: ## Roda um lab: make run-07 [ARGS="web webui api"]
	@if [ "$(MAKECMDGOALS)" = "run-" ]; then \
		echo "ERRO: informe o número do lab, ex.: make run-00"; exit 1; \
	fi; \
	dirs="$$(find labs -maxdepth 1 -type d -name '$**' | sort)"; \
	n=$$(printf '%s\n' "$$dirs" | grep -c .); \
	if [ "$$n" -eq 0 ]; then echo "ERRO: nenhum lab casa com 'labs/$**'"; exit 1; fi; \
	if [ "$$n" -gt 1 ]; then \
		echo "ERRO: prefixo 'labs/$**' é ambíguo, casou com:"; \
		printf '%s\n' "$$dirs" | sed 's/^/  - /'; \
		exit 1; \
	fi; \
	dir="$$dirs"; \
	if [ ! -f "$$dir/main.go" ]; then echo "ERRO: $$dir ainda é um esqueleto (sem main.go)"; exit 1; fi; \
	if [ -f .env ]; then set -a && . ./.env && set +a; fi; \
	echo "→ $(GO) run ./$$dir $(ARGS)"; \
	$(GO) run ./$$dir $(ARGS)

.PHONY: test
test: ## Roda todos os testes (nenhum precisa de LLM)
	$(GO) test ./...

.PHONY: lint
lint: ## golangci-lint sobre o módulo
	@command -v golangci-lint >/dev/null || { echo "ERRO: golangci-lint não encontrado"; exit 1; }
	golangci-lint run ./...

.PHONY: infra-up
infra-up: ## Sobe o Qdrant (labs 05, 12, 13, 19)
	docker compose up -d qdrant
	@echo "→ Qdrant REST :6333  gRPC :6334  UI http://localhost:6333/dashboard"

.PHONY: infra-up-pgvector
infra-up-pgvector: ## Sobe também o PostgreSQL + pgvector (exercício do lab 05)
	docker compose --profile pgvector up -d
	@echo "→ pgvector em localhost:5433 (db adklabs, user adk)"

.PHONY: infra-up-jaeger
infra-up-jaeger: ## Sobe também o Jaeger (backend de trace do lab 18)
	docker compose --profile otel up -d
	@echo "→ Jaeger UI http://localhost:16686  OTLP HTTP :4318  gRPC :4317"

.PHONY: infra-down
infra-down: ## Derruba a infra e apaga os volumes
	docker compose --profile pgvector --profile otel down -v
