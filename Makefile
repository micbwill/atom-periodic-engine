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


rustbin:
	cargo build --release --bin atom-rust-edge --manifest-path rust_core/Cargo.toml
	cp rust_core/target/release/atom-rust-edge dist/ 2>/dev/null || true

shardbench:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/shardbench

bencharena:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/bencharena

e2e:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/e2e

tla:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/modelcheck

release-all: rustbin
	mkdir -p dist
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-node ./cmd/node
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-e2e ./cmd/e2e
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-bencharena ./cmd/bencharena
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-clusterledger ./cmd/clusterledger
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-uringbench ./cmd/uringbench
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-slacheck ./cmd/slacheck
	CGO_ENABLED=1 go build -ldflags="-s -w" -o dist/atom-live ./cmd/live
	cp rust_core/target/release/atom-rust-edge dist/atom-rust-edge
	tar -czf dist/atom-periodic-engine-v6.1.0-linux-amd64.tar.gz -C dist \
		atom-node atom-e2e atom-bencharena atom-clusterledger atom-uringbench atom-slacheck atom-live atom-rust-edge

saas:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/saas

sanitize:
	CGO_ENABLED=1 CGO_CFLAGS="-O1 -g -fsanitize=address,undefined -fno-omit-frame-pointer" CGO_LDFLAGS="-fsanitize=address,undefined" go test -v ./pkg/ledger ./pkg/crypto ./pkg/gpu

fuzz:
	CGO_ENABLED=1 go test -fuzz=FuzzDoubleEntryLedgerInvariants -fuzztime=5s ./pkg/ledger

shadow:
	CGO_ENABLED=1 go test -v ./pkg/shadow

molecules:
	CGO_ENABLED=1 go test -v ./pkg/molecules

fabric:
	CGO_ENABLED=1 go test -v ./pkg/fabric

quantum:
	CGO_ENABLED=1 go test -v ./pkg/quantum

recover-drops:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/recoverdrops

wizard:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/wizard

wizard-train:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/wizard --train

council:
	CGO_ENABLED=1 go test -v ./pkg/council

completion:
	CGO_ENABLED=1 go build -ldflags="-s -w" -o ./epistemic ./cmd/epistemic && ./epistemic completion > scripts/epistemic_completion.bash

derive:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/autogen && CGO_ENABLED=1 go build -ldflags="-s -w" -o ./ep ./cmd/epistemic && cp ./ep ./epistemic && ./ep completion > scripts/epistemic_completion.bash && $(MAKE) --no-print-directory docs

docs:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/docgen

media:
	./scripts/capture_media.sh

lineage:
	CGO_ENABLED=1 go test -v ./pkg/lineage

swh-harvest:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/swharvest

swarm:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/swarm

deep-swarm:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/swarm

frontier:
	CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/frontier
