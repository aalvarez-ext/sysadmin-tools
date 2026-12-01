.PHONY: build dist clean
build:
	go build -o dirdiff .
dist:
	mkdir -p dist
	GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -o dist/dirdiff-linux-amd64 .
	GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/dirdiff-windows-amd64.exe .
	GOOS=darwin  GOARCH=arm64 go build -ldflags="-s -w" -o dist/dirdiff-darwin-arm64 .
clean:
	rm -rf dist dirdiff
