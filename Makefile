.PHONY: run rust wasm zig clean

run:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/node

rust:
	cargo build --release --manifest-path rust_core/Cargo.toml

wasm:
	cargo build --release --target wasm32-unknown-unknown --manifest-path rust_core/Cargo.toml

zig:
	zig build

clean:
	rm -rf cold_atoms zig-out zig-cache /tmp/atom_lattice.wal rust_core/target

fedtest:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/fedtest

chaostest:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/chaostest

cockpit:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/cockpit

timetravel:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/timetravel

test:
	CGO_ENABLED=1 go test -v ./pkg/...

enterprise:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/enterprise

live:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/live

compare:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/vs_baseline

gpubench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/gpubench

ledgerbench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/ledgerbench

clusterledger:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/clusterledger

slacheck:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/slacheck

release:
	mkdir -p dist
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-node ./cmd/node
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-slacheck ./cmd/slacheck
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-clusterledger ./cmd/clusterledger
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-live ./cmd/live
	tar -czf dist/atom-periodic-engine-v3.0.0-linux-amd64.tar.gz -C dist atom-node atom-slacheck atom-clusterledger atom-live

release:
	mkdir -p dist
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-node ./cmd/node
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-slacheck ./cmd/slacheck
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-clusterledger ./cmd/clusterledger
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-live ./cmd/live
	tar -czf dist/atom-periodic-engine-v3.0.0-linux-amd64.tar.gz -C dist atom-node atom-slacheck atom-clusterledger atom-live

directbench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/directbench
