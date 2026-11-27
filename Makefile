.PHONY: build vet test vectors check traces

build:
	go build -o bin/ ./...

vet:
	go vet ./...

test:
	go test ./...

vectors:
	python3 -I protocol/gen_vectors.py

check: vet build test

# Traços das campanhas (sementes 1–10) e do piloto (1001–1003).
traces: build
	bin/tracegen -map maps/arena.json -agents 2,4,8,16,32 -seeds 1-10 -out traces/arena
	bin/tracegen -map maps/arena_flat.json -agents 16 -seeds 1-10 -out traces/arena_flat
	bin/tracegen -map maps/arena.json -agents 16,32 -seeds 1001-1003 -out traces/pilot
