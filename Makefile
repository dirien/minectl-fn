PROJECT-ID    := minectl-fn
FILES         := $(shell find * -type f ! -path 'vendor/*' -name '*.go')
.DEFAULT_GOAL := help
GOBIN         ?= $(shell go env GOPATH)/bin

GOLANGCI_LINT_VERSION := v2.15.0
GOLANGCI_LINT         := $(GOBIN)/golangci-lint


.PHONY: lint
lint: golangci-lint

.PHONY: golangci-lint
golangci-lint: ## Run golangci-lint with the settings in .golangci.yml
	@$(GOLANGCI_LINT) version 2>/dev/null | grep -q "version $(GOLANGCI_LINT_VERSION:v%=%) " || \
		GOBIN=$(GOBIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	$(GOLANGCI_LINT) run --timeout 10m ./...

.PHONY: test
test: ## Run the tests against the codebase
	go test -v ./...

.PHONY: docker-build-java-version
docker-build-java-version:
	docker build -f Dockerfile.java-version . -t gcr.io/$(PROJECT-ID)/java-version

.PHONY: build-java-version
build-java-version: clean test ## Build the binaries
	mkdir -p bin/
	CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w" -a -installsuffix cgo -o bin/$(NAME) ./cmd/java-version

.PHONY: docker-build-bedrock-version
docker-build-bedrock-version:
	docker build -f Dockerfile.bedrock-version . -t gcr.io/$(PROJECT-ID)/bedrock-version

.PHONY: build-bedrock-version
build-bedrock-version: clean test ## Build the binaries
	mkdir -p bin/
	CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w" -a -installsuffix cgo -o bin/$(NAME) ./cmd/bedrock-version

.PHONY: docker-build-install-script
docker-build-install-script:
	docker build -f Dockerfile.install-script . -t gcr.io/$(PROJECT-ID)/install-script

.PHONY: build-install-script
build-install-script: clean test ## Build the binaries
	mkdir -p bin/
	CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w" -a -installsuffix cgo -o bin/$(NAME) ./cmd/install-script



.PHONY: clean
clean: ## Remove binary if it exists
	rm -rf bin/

.PHONY: coverage
coverage: ## Generates coverage report
	rm -rf *.out
	go test -v ./... -coverpkg=./... -coverprofile=coverage.out

.PHONY: help
help: ## Displays this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'
