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
	eng, _ := wal.OpenAtomEngine("/tmp/swarm_hot.wal", "./harvest_wal", 1<<18, 1<<20, -1)
	chain := lineage.NewSingleLineageChain([]byte("EPISTEMIC-SWARM-HARVEST-GENESIS-V61"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)

	rep := harvest.RunConcurrentBotSwarm(eng, chain, nil)
	if eng != nil {
		eng.Close()
	}

	var md strings.Builder
	md.WriteString("# Multi-Bot Strategic Swarm Harvest Report (`v61.0.0`)\n\n")
	md.WriteString(fmt.Sprintf("- **Timestamp (UTC):** `%s` | **Elapsed:** `%.2fs`\n", time.Now().UTC().Format(time.RFC3339), rep.ElapsedSec))
	md.WriteString(fmt.Sprintf("- **Active Clan Bots:** %d | **Total Endpoints Harvested:** %d | **Total 64B `Atomus` Sealed:** %d\n",
		rep.TotalBots, rep.TotalPages, rep.TotalAtoms))
	md.WriteString(fmt.Sprintf("- **SingleLineageChain Head:** `Seq=%d` | `HeadCRC32C=%s`\n\n", rep.HeadSeq, rep.HeadCRC32C))

	md.WriteString("## Bot Breakdown by Sovereign Clan\n\n")
	md.WriteString("| Clan Bot | Sovereign Clan | Endpoints | Atomus Slices |\n")
	md.WriteString("| :--- | :--- | :---: | :---: |\n")
	for _, b := range rep.BotBreakdown {
		md.WriteString(fmt.Sprintf("| **`%s`** | %s | %d | %d |\n", b.BotName, b.Clan, b.PagesCrawled, b.AtomsSealed))
	}

	md.WriteString("\n## Sealed Strategic Payloads (GitHub, Software Heritage, OpenAlex & arXiv)\n\n")
	md.WriteString("| Bot | Endpoint URL | HTTP | Bytes | Atoms |\n")
	md.WriteString("| :--- | :--- | :---: | :---: | :---: |\n")
	for _, b := range rep.BotBreakdown {
		for _, r := range b.Records {
			md.WriteString(fmt.Sprintf("| `%s` | `%s` | %d | %d | %d |\n", b.BotName, r.URL, r.StatusCode, r.BytesRead, r.AtomizedCount))
		}
	}

	_ = os.WriteFile("SWARM_HARVEST_REPORT.md", []byte(md.String()), 0644)
	fmt.Printf("=== MULTI-BOT SWARM HARVEST COMPLETE (%.2fs): %d Bots | %d Endpoints -> %d Atoms (HeadSeq=%d | HeadCRC=%s) ===\n",
		rep.ElapsedSec, rep.TotalBots, rep.TotalPages, rep.TotalAtoms, rep.HeadSeq, rep.HeadCRC32C)
	fmt.Println("Report saved to ./SWARM_HARVEST_REPORT.md")
}
