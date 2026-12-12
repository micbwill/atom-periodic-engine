package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"atom-periodic-engine/pkg/harvest"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	_ = os.MkdirAll("./harvest_wal", 0755)
	eng, _ := wal.OpenAtomEngine("/tmp/swh_hot.wal", "./harvest_wal", 1<<16, 1<<18, -1)
	chain := lineage.NewSingleLineageChain([]byte("SOFTWARE-HERITAGE-HARVEST-GENESIS"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)

	queries := []string{"io_uring", "tigerbeetle", "disruptor", "quantum-annealing", "atom-periodic-engine"}
	rep, err := harvest.HarvestSoftwareHeritage(eng, chain, "", queries)
	if err != nil {
		fmt.Printf("Software Heritage harvest warning: %v\n", err)
	}

	saveRep, saveErr := harvest.TriggerSoftwareHeritageSave(eng, chain, "", "https://github.com")
	if eng != nil {
		eng.Close()
	}

	var md strings.Builder
	md.WriteString("# Software Heritage Live Archive Harvest & Save Receipt (`v60.0.0`)\n\n")
	md.WriteString(fmt.Sprintf("- **Timestamp (UTC):** `%s`\n", time.Now().UTC().Format(time.RFC3339)))
	md.WriteString(fmt.Sprintf("- **Endpoints Harvested:** %d | **Total 64B `Atomus` Records Sealed:** %d\n",
		rep.PagesCrawled+saveRep.PagesCrawled, rep.TotalAtoms+saveRep.TotalAtoms))
	if saveErr == nil && len(saveRep.Records) > 0 {
		md.WriteString(fmt.Sprintf("- **Save Code Now (`atom-periodic-engine`) HTTP Status:** `%d` | `SHA256`: `%s`\n",
			saveRep.Records[0].StatusCode, saveRep.Records[0].SHA256))
	}
	md.WriteString(fmt.Sprintf("- **SingleLineageChain Head:** `Seq=%d` | `HeadCRC32C=%s`\n\n", saveRep.HeadSeq, saveRep.HeadCRC32C))

	md.WriteString("## Harvested Software Heritage Endpoints\n\n")
	md.WriteString("| Endpoint URL | HTTP | Bytes | Atomus Slices | SHA-256 |\n")
	md.WriteString("| :--- | :---: | :---: | :---: | :--- |\n")
	for _, r := range append(rep.Records, saveRep.Records...) {
		md.WriteString(fmt.Sprintf("| `%s` | %d | %d | %d | `%s` |\n",
			r.URL, r.StatusCode, r.BytesRead, r.AtomizedCount, r.SHA256))
	}

	_ = os.WriteFile("SWH_HARVEST_REPORT.md", []byte(md.String()), 0644)
	fmt.Printf("=== SOFTWARE HERITAGE HARVEST COMPLETE: %d Endpoints -> %d Atoms (HeadSeq=%d | HeadCRC=%s) ===\n",
		rep.PagesCrawled+saveRep.PagesCrawled, rep.TotalAtoms+saveRep.TotalAtoms, saveRep.HeadSeq, saveRep.HeadCRC32C)
	fmt.Println("Report saved to ./SWH_HARVEST_REPORT.md")
}
