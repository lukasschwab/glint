sources = $(shell find . -type f -name '*.go' ! -name '*_test.go' ! -path './.git/*')

bin/glint: Makefile go.mod go.sum $(sources)
	go build -trimpath -buildvcs=false -o $@ ./tools/lint

.PHONY: lint
lint: bin/glint
	$< -trimpath ./...
