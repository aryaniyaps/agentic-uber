BIN_DIR := bin
APP_BIN := $(BIN_DIR)/agentic-uber

.PHONY: build run test replay-all fmt pelias-clone pelias-create pelias-bootstrap pelias-import pelias-up pelias-down pelias-status pelias-test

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

pelias-clone:
	bash ./scripts/pelias.sh clone

pelias-create:
	bash ./scripts/pelias.sh create

pelias-bootstrap:
	bash ./scripts/pelias.sh bootstrap

pelias-import:
	bash ./scripts/pelias.sh import

pelias-up:
	bash ./scripts/pelias.sh up

pelias-down:
	bash ./scripts/pelias.sh down

pelias-status:
	bash ./scripts/pelias.sh status

pelias-test:
	bash ./scripts/pelias.sh test
