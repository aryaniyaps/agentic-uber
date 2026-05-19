BIN_DIR := bin
APP_BIN := $(BIN_DIR)/agentic-uber

.PHONY: build run test replay-all fmt

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(APP_BIN) ./cmd/agentic-uber

run: build
	./$(APP_BIN) console

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal ./scripts

replay-all: build
	./$(APP_BIN) console --replay scenarios/01_happy_path.json
	./$(APP_BIN) console --replay scenarios/02_price_comparison.json
	./$(APP_BIN) console --replay scenarios/03_bad_address.json
	./$(APP_BIN) console --replay scenarios/04_surge_edge.json
	./$(APP_BIN) console --replay scenarios/05_cancellation.json
