.PHONY: build run test lint docker-build docker-run tidy

build:
	go build -o bin/server .

run:
	go run .

test:
	go test ./...

lint:
	golangci-lint run

tidy:
	go mod tidy

docker-build:
	docker build -t tradingsandbox-go-api .

docker-run:
	docker run --rm -p 8080:8080 --env-file .env tradingsandbox-go-api
