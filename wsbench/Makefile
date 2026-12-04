BIN ?= $(HOME)/.local/bin

build:
	go build -o wsbench .

install: build
	cp wsbench $(BIN)/wsbench.new && mv -f $(BIN)/wsbench.new $(BIN)/wsbench

test:
	go vet ./...

.PHONY: build install test
