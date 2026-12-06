.PHONY: build test check demo
build:
	go build -trimpath -o bin/vaw ./cmd/vaw
test:
	go test ./...
check:
	go vet ./...
demo: build
	./bin/vaw build --config starter/vaw.yaml
