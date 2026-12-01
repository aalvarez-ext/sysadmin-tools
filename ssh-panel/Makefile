BIN ?= $(HOME)/.local/bin

build:
	go build -o s-go .

install: build
	cp s-go $(BIN)/s-go.new && mv -f $(BIN)/s-go.new $(BIN)/s-go

test:
	go vet ./...

.PHONY: build install test
