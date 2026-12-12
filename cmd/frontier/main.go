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

	eng, _ := wal.OpenAtomEngine("/tmp/frontier_hot.wal", "./harvest_wal", 1<<18, 1<<20, -1)
	chain := lineage.NewSingleLineageChain([]byte("EPISTEMIC-FRONTIER-ROUTER-GENESIS-V63"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)

	cats := []string{"quant-ph", "cs.OS", "cs.DB", "cs.DC", "cs.CR", "cs.HC"}
	fmt.Println("=== LAUNCHING STATEFUL MULTI-FRONTIER ROUTER (arXiv + OpenAlex + Crossref + GitHub + Software Heritage) ===")
	rep := harvest.RunFrontierRouter(eng, chain, harvest.DefaultFrontierEndpoints(), "frontier_cursor.json", cats, 1, 1000*time.Millisecond)
	if eng != nil {
		eng.Close()
	}

	var md strings.Builder
	md.WriteString(fmt.Sprintf("# Multi-Frontier Research & Code Archive Report (Run #%d | `v63.1.0`)\n\n", rep.RunNumber))
	md.WriteString(fmt.Sprintf("- **Timestamp (UTC):** `%s` | **Elapsed:** `%.2fs`\n", time.Now().UTC().Format(time.RFC3339), rep.ElapsedSec))
	md.WriteString(fmt.Sprintf("- **New Unique arXiv Papers:** %d (Duplicates Skipped: %d) | **API Pages Sealed:** %d\n",
		rep.NewArxivPapers, rep.SkippedDuplicates, rep.APIEndpointsSealed))
	md.WriteString(fmt.Sprintf("- **New Cross-Routed GitHub Repos:** %d | **Atoms Sealed This Run:** %d (Cumulative: %d)\n",
		len(rep.CrossRoutedRepos), rep.TotalAtomsSealed, rep.CumulativeAtoms))
	md.WriteString(fmt.Sprintf("- **SingleLineageChain Head:** `Seq=%d` | `HeadCRC32C=%s`\n\n", rep.HeadSeq, rep.HeadCRC32C))

	if len(rep.SamplePaperTitles) > 0 {
		md.WriteString("## 1. Newly Harvested Frontier arXiv Preprints\n\n")
		for _, title := range rep.SamplePaperTitles {
			md.WriteString(fmt.Sprintf("- %s\n", title))
		}
		md.WriteString("\n")
	}

	if len(rep.CrossRoutedRepos) > 0 {
		md.WriteString("## 2. Newly Discovered Repositories Cross-Routed to Software Heritage\n\n")
		for _, r := range rep.CrossRoutedRepos {
			md.WriteString(fmt.Sprintf("- `%s`\n", r))
		}
	}

	_ = os.WriteFile("FRONTIER_ARCHIVE_REPORT.md", []byte(md.String()), 0644)
	fmt.Printf("=== FRONTIER RUN #%d COMPLETE (%.2fs): +%d New arXiv Papers | +%d Cross-Routed Repos -> +%d Atoms (Cumulative=%d) ===\n",
		rep.RunNumber, rep.ElapsedSec, rep.NewArxivPapers, len(rep.CrossRoutedRepos), rep.TotalAtomsSealed, rep.CumulativeAtoms)
	fmt.Println("Cursor persisted to ./frontier_cursor.json | Report saved to ./FRONTIER_ARCHIVE_REPORT.md")
}
