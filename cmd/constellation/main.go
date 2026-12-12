package main

import (
	"encoding/json"
	"fmt"
	"os"

	"atom-periodic-engine/pkg/constellation"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	_ = os.MkdirAll("./harvest_wal", 0755)
	eng, err := wal.OpenAtomEngine("/tmp/tier4_constellation.wal", "./harvest_wal", 1<<14, 1<<16, -1)
	if err != nil {
		panic(err)
	}
	defer eng.Close()

	chain := lineage.NewSingleLineageChain([]byte("EPISYSDB-TIER4-CONSTELLATION-GENESIS"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)
	rep, err := constellation.ExecuteTier4Constellation(eng, chain, 61103)
	if err != nil {
		panic(err)
	}
	raw, _ := json.MarshalIndent(rep, "", "  ")
	_ = os.WriteFile("TIER4_CONSTELLATION_MANIFEST.json", raw, 0644)
	fmt.Println(string(raw))
}
