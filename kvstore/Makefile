# Common development tasks. Run `make help` to list them.

BINARY := kvstore

.PHONY: all build run test fmt lint clean help

all: fmt lint test build ## Format, lint, test and build

build: ## Build the kvstore binary
	go build -o $(BINARY) .

run: build ## Build and start the interactive CLI
	./$(BINARY)

test: ## Run the unit and end-to-end tests
	go test -race ./...

fmt: ## Format the code with gofmt
	gofmt -w .

lint: ## Run go vet and golangci-lint
	go vet ./...
	golangci-lint run ./...

clean: ## Remove the binary and the database file
	rm -f $(BINARY) data.db

help: ## Show this help
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-8s %s\n", $$1, $$2}'
