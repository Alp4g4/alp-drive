APP     := alp-drive
BIN_DIR := bin
PLUGINS := go clean-coder

# the same database as the app: DATABASE_PATH from .env, overridable with make ... DATABASE_PATH=other.db
-include .env
DATABASE_PATH ?= alp-drive.db

MIGRATIONS    := internal/infrastructure/sqlite/migrations
GOOSE         := go tool goose -dir $(MIGRATIONS)

export GOOSE_DRIVER   ?= sqlite3
export GOOSE_DBSTRING ?= file:$(DATABASE_PATH)?_pragma=foreign_keys(1)&_time_format=sqlite

.DEFAULT_GOAL := help

.PHONY: help run build test cover fmt vet check-deps tidy check clean skill-reload agent-dev agent-dev-review agent-techlead agent-techlead-revise \
	migrate-create migrate-up migrate-down migrate-status migrate-check sqlc-generate sqlc-check

help: ## list the targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

run: ## run the server (reads .env when present)
	go run ./cmd/$(APP)

build: ## build the binary into bin/
	go build -o $(BIN_DIR)/$(APP) ./cmd/$(APP)

test: ## run the tests with the race detector
	go test -race ./...

cover: ## run the tests and open the coverage report in the browser
	go test -coverprofile=cover.out ./...
	go tool cover -func=cover.out | tail -1
	go tool cover -html=cover.out

fmt: ## format the code
	gofmt -w .

vet: ## run go vet
	go vet ./...

check-deps: ## check the dependency rule of the clean architecture
	scripts/check-deps.sh

tidy: ## tidy go.mod and go.sum
	go mod tidy

check: ## everything CI runs: a change is done when this passes
	test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w on the files above" && exit 1)
	go vet ./...
	scripts/check-deps.sh
	go mod tidy -diff
	$(MAKE) sqlc-check
	$(MAKE) migrate-check
	go test ./...

clean: ## remove the build output and the coverage profile
	rm -rf $(BIN_DIR) cover.out

skill-reload: ## install or update the alp-agora plugins of this project
	claude plugin marketplace update alp-agora
	@for p in $(PLUGINS); do \
		claude plugin install $$p@alp-agora --scope project && \
		claude plugin update $$p@alp-agora --scope project || exit 1; \
	done

agent-dev: ## run the dev agent on a task: make agent-dev task=4
	@test -n "$(task)" || (echo "usage: make agent-dev task=<issue>" && exit 1)
	$(MAKE) skill-reload
	claude --agent dev "implement #$(task)"

agent-dev-review: ## run the dev agent on the review of its pull request: make agent-dev-review pr=6
	@test -n "$(pr)" || (echo "usage: make agent-dev-review pr=<pull request>" && exit 1)
	$(MAKE) skill-reload
	claude --agent dev "apply review #$(pr)"

agent-techlead: ## run the tech lead agent on a spec: make agent-techlead spec=8
	@test -n "$(spec)" || (echo "usage: make agent-techlead spec=<issue>" && exit 1)
	$(MAKE) skill-reload
	claude --agent techlead "plan #$(spec)"

agent-techlead-revise: ## run the tech lead agent on the comments of its plan: make agent-techlead-revise spec=8
	@test -n "$(spec)" || (echo "usage: make agent-techlead-revise spec=<issue>" && exit 1)
	$(MAKE) skill-reload
	claude --agent techlead "revise #$(spec)"

migrate-create: ## make migrate-create name=add_node_description
	@test -n "$(name)" || (echo "usage: make migrate-create name=<verb>_<object>" && exit 1)
	$(GOOSE) create $(name) sql

migrate-up: ## apply every pending migration to DATABASE_PATH
	$(GOOSE) up

migrate-down: ## roll back the last migration of DATABASE_PATH
	$(GOOSE) down

migrate-status: ## list applied and pending migrations of DATABASE_PATH
	$(GOOSE) status

migrate-check: ## up, down to 0, up, on a throwaway database
	@db=$$(mktemp -d)/check.db; \
	export GOOSE_DBSTRING="file:$$db?_pragma=foreign_keys(1)&_time_format=sqlite"; \
	$(GOOSE) up && $(GOOSE) reset && $(GOOSE) up; \
	status=$$?; rm -rf "$$(dirname $$db)"; exit $$status

sqlc-generate: ## regenerate the Go code of the SQL queries
	go tool sqlc generate

sqlc-check: ## the queries match the migrations and the generated code is up to date
	go tool sqlc vet
	go tool sqlc diff
