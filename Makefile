.PHONY: build vet test vectors check

build:
	go build -o bin/ ./...

vet:
	go vet ./...

test:
	go test ./...

vectors:
	python3 -I protocol/gen_vectors.py

check: vet build test
