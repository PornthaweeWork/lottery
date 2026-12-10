.PHONY: run build test cover lint proto docker-up docker-down

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./... -race -count=1

cover:
	go test ./... -coverprofile=coverage.out && go tool cover -func=coverage.out

lint:
	go vet ./...

# Requires buf, protoc-gen-go and protoc-gen-go-grpc in PATH.
proto: ## regenerate gRPC code from api/proto
	buf generate

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down
