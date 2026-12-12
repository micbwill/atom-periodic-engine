package main

import (
	"encoding/json"
	"fmt"
	"os"

	"atom-periodic-engine/pkg/lattice"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	_ = os.MkdirAll("./harvest_wal", 0755)
	eng, err := wal.OpenAtomEngine("/tmp/lattice_tier.wal", "./harvest_wal", 1<<14, 1<<16, -1)
	if err != nil {
		panic(err)
	}
	defer eng.Close()

	chain := lineage.NewSingleLineageChain([]byte("EPISYSDB-TIER3-LATTICE-GENESIS"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)
	cats := []string{"quant-ph", "cs.OS", "cs.DB", "cs.DC", "cs.CR", "cs.AR", "cs.SE", "cs.LO", "cs.PL", "cs.CV", "cs.MM", "math-ph", "math.OC"}
	repos := []string{
		"https://github.com",
		"https://github.com",
		"https://github.com",
		"https://github.com",
	}

	rep, err := lattice.DiscoverAndSynthesizeLattices(eng, chain, cats, repos)
	if err != nil {
		panic(err)
	}
	raw, _ := json.MarshalIndent(rep, "", "  ")
	_ = os.WriteFile("SUPRA_LATTICE_MANIFEST.json", raw, 0644)
	fmt.Println(string(raw))
}
