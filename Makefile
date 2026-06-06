GO  ?= go
BIN := bin/bookingd

.PHONY: build run test test-race vet lint generate tidy clean

build: ## build the bookingd binary
	$(GO) build -o $(BIN) ./cmd/bookingd

run: ## run bookingd on the in-memory backend
	$(GO) run ./cmd/bookingd

test: ## run unit tests
	$(GO) test ./... -count=1

test-race: ## run unit tests with the race detector
	$(GO) test ./... -race -count=1

vet: ## run go vet
	$(GO) vet ./...

lint: ## lint the protobuf contract
	buf lint

generate: ## regenerate gRPC stubs from proto (requires buf)
	buf lint
	buf generate

tidy: ## tidy go.mod / go.sum
	$(GO) mod tidy

clean:
	rm -rf bin
