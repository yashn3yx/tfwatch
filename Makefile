.PHONY: build install test lint ci clean run list docker-up docker-down publish-examples

BINARY_NAME=tfwatch
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_DIR=build

build:
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	go build -ldflags="-s -w -X main.version=$(VERSION)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/tfwatch
	@echo "Built $(BUILD_DIR)/$(BINARY_NAME)"

install: build
	@cp $(BUILD_DIR)/$(BINARY_NAME) /usr/local/bin/
	@echo "Installed"

test:
	go test -v -race -coverprofile=coverage.out -covermode=atomic ./...

lint:
	golangci-lint run ./...

ci: lint test build

run: build
	./$(BUILD_DIR)/$(BINARY_NAME) --dir ./examples/eks-cluster

list: build
	./$(BUILD_DIR)/$(BINARY_NAME) --list --dir ./examples/eks-cluster

docker-up:
	docker compose -f deploy/docker-compose.yml up -d

docker-down:
	docker compose -f deploy/docker-compose.yml down

publish-examples: build
	@for dir in examples/*/; do \
		echo "Publishing $$dir..."; \
		./$(BUILD_DIR)/$(BINARY_NAME) --dir "$$dir" || true; \
	done

clean:
	rm -rf $(BUILD_DIR)
