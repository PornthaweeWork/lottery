.PHONY: run build test test-integration cover lint proto docker-up docker-down

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./... -race -count=1

# Requires a running MongoDB, e.g. `docker compose up -d mongo`.
test-integration:
	MONGODB_TEST_URI=mongodb://localhost:27017 go test ./internal/adapter/mongodb/... -run Integration -count=1 -v

cover:
	go test ./internal/... -coverprofile=coverage.out && go tool cover -func=coverage.out

lint:
	go vet ./...

# Requires buf, protoc-gen-go and protoc-gen-go-grpc in PATH.
proto: ## regenerate gRPC code from api/proto
	buf generate

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down
