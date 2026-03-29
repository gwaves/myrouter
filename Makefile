.PHONY: build run clean test

BINARY_NAME=gateway
BUILD_DIR=bin

build:
	mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/gateway

run: build
	./$(BUILD_DIR)/$(BINARY_NAME) --config config.yaml

clean:
	rm -rf $(BUILD_DIR)

test:
	go test -v ./...

fmt:
	go fmt ./...

lint:
	golangci-lint run

deps:
	go mod tidy
