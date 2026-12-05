PROJECT-ID    := minectl-fn
REGION        := europe-west4
REGISTRY      := $(REGION)-docker.pkg.dev/$(PROJECT-ID)/minectl
GOBIN         ?= $(shell go env GOPATH)/bin
# renovate: datasource=github-releases depName=golangci/golangci-lint
GOLANGCI_LINT_VERSION := v2.15.0
FILES         := $(shell find * -type f ! -path 'vendor/*' -name '*.go')
.DEFAULT_GOAL := help
Version       := $(shell git describe --tags --dirty 2>/dev/null)
GitCommit     := $(shell git rev-parse HEAD 2>/dev/null)


.PHONY: lint
lint: golangci-lint ## Lint the Go code

.PHONY: golangci-lint
golangci-lint: ## Format and lint the Go code with golangci-lint v2
	@hash golangci-lint > /dev/null 2>&1; if [ $$? -ne 0 ]; then \
		GOBIN=$(GOBIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
	fi
	golangci-lint fmt
	golangci-lint run --timeout 10m

.PHONY: tf-lint
tf-lint: ## Format-check, validate and lint the Terraform configuration in infra/
	terraform -chdir=infra fmt -check -recursive
	terraform -chdir=infra init -backend=false -input=false
	terraform -chdir=infra validate
	tflint --chdir=infra --init
	tflint --recursive --chdir=infra

.PHONY: test
test: ## Run the tests against the codebase
	go test -v ./...

.PHONY: docker-build-java-version
docker-build-java-version: ## Build the java-version image
	docker build -f Dockerfile.java-version . -t $(REGISTRY)/java-version

.PHONY: docker-push-java-version
docker-push-java-version: ## Push the java-version image to Artifact Registry
	docker push $(REGISTRY)/java-version

.PHONY: build-java-version
build-java-version: clean test ## Build the binaries
	mkdir -p bin/
	CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w -X main.version=$(Version) -X main.commit=$(GitCommit)" -a -installsuffix cgo -o bin/java-version ./cmd/java-version

.PHONY: docker-build-bedrock-version
docker-build-bedrock-version: ## Build the bedrock-version image
	docker build -f Dockerfile.bedrock-version . -t $(REGISTRY)/bedrock-version

.PHONY: docker-push-bedrock-version
docker-push-bedrock-version: ## Push the bedrock-version image to Artifact Registry
	docker push $(REGISTRY)/bedrock-version

.PHONY: build-bedrock-version
build-bedrock-version: clean test ## Build the binaries
	mkdir -p bin/
	CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w -X main.version=$(Version) -X main.commit=$(GitCommit)" -a -installsuffix cgo -o bin/bedrock-version ./cmd/bedrock-version

.PHONY: docker-build-install-script
docker-build-install-script: ## Build the install-script image
	docker build -f Dockerfile.install-script . -t $(REGISTRY)/install-script

.PHONY: docker-push-install-script
docker-push-install-script: ## Push the install-script image to Artifact Registry
	docker push $(REGISTRY)/install-script

.PHONY: build-install-script
build-install-script: clean test ## Build the binaries
	mkdir -p bin/
	CGO_ENABLED=0 GOOS=linux go build -ldflags "-s -w -X main.version=$(Version) -X main.commit=$(GitCommit)" -a -installsuffix cgo -o bin/install-script ./cmd/install-script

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
