.PHONY: build build-all wasm test clean

GO ?= go

build:
	$(GO) build -o bin/toss ./cmd/toss

build-all:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o dist/toss_linux_amd64   ./cmd/toss
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 $(GO) build -trimpath -ldflags="-s -w" -o dist/toss_linux_arm64   ./cmd/toss
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o dist/toss_darwin_amd64  ./cmd/toss
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 $(GO) build -trimpath -ldflags="-s -w" -o dist/toss_darwin_arm64  ./cmd/toss
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o dist/toss_windows_amd64.exe ./cmd/toss
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 $(GO) build -trimpath -ldflags="-s -w" -o dist/toss_windows_arm64.exe ./cmd/toss

wasm:
	GOOS=js GOARCH=wasm $(GO) build -o web/toss.wasm ./cmd/toss-wasm
	cp "$(shell $(GO) env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js

test:
	$(GO) test -v ./...

clean:
	rm -rf bin dist web/toss.wasm web/wasm_exec.js
