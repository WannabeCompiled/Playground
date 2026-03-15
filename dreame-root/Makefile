.PHONY: build build-linux test clean lint

build:
	go build -o dreame-root .

build-linux:
	GOOS=linux GOARCH=amd64 go build -o dreame-root .

test:
	go test ./...

clean:
	rm -f dreame-root

lint:
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run || echo "golangci-lint not installed, skipping"
