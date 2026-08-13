.DEFAULT_GOAL := help

# Every Go command runs inside a container, so a working Docker install is the only
# prerequisite — no local Go toolchain is needed.
# The Debian-based image is used rather than alpine because the race detector needs cgo.
GO_IMAGE      ?= golang:1.25
LINT_IMAGE    ?= golangci/golangci-lint:v2.6-alpine
MODULE_CACHE  ?= hm-gomod
BUILD_CACHE   ?= hm-gocache

DOCKER_GO = docker run --rm \
	-v "$(CURDIR)":/app -w /app \
	-v $(MODULE_CACHE):/go/pkg/mod \
	-v $(BUILD_CACHE):/root/.cache/go-build \
	$(GO_IMAGE)

DOCKER_LINT = docker run --rm \
	-v "$(CURDIR)":/app -w /app \
	-v $(MODULE_CACHE):/go/pkg/mod \
	-v $(BUILD_CACHE):/root/.cache/go-build \
	$(LINT_IMAGE)

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

## --- stack -------------------------------------------------------------------

.PHONY: up
up: ## Build and start nginx + api + postgres + mock HIS
	docker compose up --build -d
	@echo "API available at http://localhost:$${NGINX_PORT:-80} (swagger: /swagger/index.html)"

.PHONY: down
down: ## Stop the stack
	docker compose down

.PHONY: clean
clean: ## Stop the stack and delete its database volume
	docker compose down -v

.PHONY: logs
logs: ## Follow the API logs
	docker compose logs -f api

.PHONY: ps
ps: ## Show the state of every service
	docker compose ps

## --- development -------------------------------------------------------------

.PHONY: build
build: ## Compile every package
	$(DOCKER_GO) go build ./...

.PHONY: test
test: ## Run the unit tests with the race detector
	$(DOCKER_GO) go test -race ./...

.PHONY: test-integration
test-integration: ## Run the database integration tests against the compose Postgres
	docker compose up -d postgres
	docker run --rm \
		--network hospital-middleware_default \
		-v "$(CURDIR)":/app -w /app \
		-v $(MODULE_CACHE):/go/pkg/mod \
		-v $(BUILD_CACHE):/root/.cache/go-build \
		-e DB_HOST=postgres -e DB_USER=postgres -e DB_PASSWORD=postgres \
		-e DB_NAME=hospital_middleware -e JWT_SECRET=integration-test-secret-at-least-32ch \
		$(GO_IMAGE) go test -tags=integration -count=1 ./internal/repository/...

.PHONY: test-cover
test-cover: ## Run the tests and report coverage per package and in total
	$(DOCKER_GO) sh -c "go test -coverprofile=coverage.out -covermode=atomic ./... && go tool cover -func=coverage.out | tail -30"

.PHONY: cover-html
cover-html: test-cover ## Render the coverage profile as coverage.html
	$(DOCKER_GO) go tool cover -html=coverage.out -o coverage.html

.PHONY: lint
lint: ## Run golangci-lint
	$(DOCKER_LINT) golangci-lint run ./...

.PHONY: fmt
fmt: ## Format the code
	$(DOCKER_GO) gofmt -s -w .

.PHONY: vet
vet: ## Run go vet
	$(DOCKER_GO) go vet ./...

.PHONY: tidy
tidy: ## Tidy go.mod and go.sum
	$(DOCKER_GO) go mod tidy

.PHONY: swagger
swagger: ## Regenerate the OpenAPI specification from the handler annotations
	$(DOCKER_GO) sh -c "go install github.com/swaggo/swag/cmd/swag@v1.16.6 && swag init -g cmd/api/main.go -o docs --parseInternal --parseDepth 2"

.PHONY: check
check: tidy vet lint test ## Everything CI runs
