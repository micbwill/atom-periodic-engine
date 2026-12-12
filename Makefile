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



directbench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/directbench


uringbench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/uringbench

release:
	mkdir -p dist
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-node ./cmd/node
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-slacheck ./cmd/slacheck
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-clusterledger ./cmd/clusterledger
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-directbench ./cmd/directbench
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-uringbench ./cmd/uringbench
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-live ./cmd/live
	tar -czf dist/atom-periodic-engine-v4.0.0-linux-amd64.tar.gz -C dist atom-node atom-slacheck atom-clusterledger atom-directbench atom-uringbench atom-live

rustbin:
	cargo build --release --bin atom-rust-edge --manifest-path rust_core/Cargo.toml
	cp rust_core/target/release/atom-rust-edge dist/ 2>/dev/null || true

shardbench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/shardbench

bencharena:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/bencharena

e2e:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/e2e
