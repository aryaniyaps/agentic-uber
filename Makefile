BIN_DIR := bin
APP_BIN := $(BIN_DIR)/agentic-uber

.PHONY: build run test fmt

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(APP_BIN) ./cmd/agentic-uber

run: build
	./$(APP_BIN) console

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal ./scripts
