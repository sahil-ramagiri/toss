.PHONY: build wasm test clean

GO ?= go

build:
	$(GO) build -o bin/toss ./cmd/toss

wasm:
	GOOS=js GOARCH=wasm $(GO) build -o web/toss.wasm ./cmd/toss-wasm
	cp "$(shell $(GO) env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js

test:
	$(GO) test -v ./...

clean:
	rm -rf bin web/toss.wasm web/wasm_exec.js
