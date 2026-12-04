.PHONY: all fmt vet hex golangci lint test demo
all: lint test demo

fmt:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

hex:
	scripts/check-hexagonal.sh

# En CI lo corre golangci-lint-action; localmente, si está instalado.
golangci:
	@if command -v golangci-lint >/dev/null; then golangci-lint run ./...; else echo "golangci-lint no instalado: se omite"; fi

lint: fmt vet hex golangci

test:
	go test -race -count=1 ./...

demo:
	go build -o bin/schedx ./cmd/schedx
	scripts/demo.sh bin/schedx
