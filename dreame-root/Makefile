.PHONY: build build-linux test clean lint demo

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

demo: build
	@command -v vhs >/dev/null 2>&1 || (echo "VHS not installed. Install: go install github.com/charmbracelet/vhs@latest" && exit 1)
	vhs demo/prep.tape
	vhs demo/status.tape
