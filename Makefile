.PHONY: build install test check demo
build:
	go build -trimpath -o bin/vaw ./cmd/vaw
install: build
	mkdir -p "$(HOME)/.local/bin"
	install -m 755 bin/vaw "$(HOME)/.local/bin/vaw"
test:
	go test ./...
check:
	go vet ./...
demo: build
	./bin/vaw build --config starter/vaw.yaml
