.PHONY: install run build test vet fmt web docker

install:
	cd backend-go && go run ./cmd/install -driver sqlite -dsn data/kami.db -admin admin

run:
	cd backend-go && go run ./cmd/server

build:
	cd backend-go && go build -trimpath -o ../bin/xxgkami ./cmd/server

test:
	cd backend-go && go test ./...

vet:
	cd backend-go && go vet ./...

fmt:
	cd backend-go && gofmt -w .

web:
	npm install && npm run build

docker:
	docker compose up -d --build
