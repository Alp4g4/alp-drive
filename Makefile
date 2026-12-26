APP     := alp-drive
BIN_DIR := bin
PLUGINS := go clean-coder

.DEFAULT_GOAL := help

.PHONY: help run build test fmt vet check-deps tidy check clean skill-reload

help: ## list the targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

run: ## run the server (reads .env when present)
	go run ./cmd/$(APP)

build: ## build the binary into bin/
	go build -o $(BIN_DIR)/$(APP) ./cmd/$(APP)

test: ## run the tests with the race detector
	go test -race ./...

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
	go test ./...

clean: ## remove the build output
	rm -rf $(BIN_DIR)

skill-reload: ## update the alp-agora plugins of this project
	claude plugin marketplace update alp-agora
	@for p in $(PLUGINS); do claude plugin update $$p@alp-agora --scope project || exit 1; done
