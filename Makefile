.PHONY: run build test tidy clean

run:
	go run ./cmd/bot

build:
	go build -o bin/bot ./cmd/bot

test:
	go test -v ./...

tidy:
	go mod tidy

clean:
	rm -rf bin/
