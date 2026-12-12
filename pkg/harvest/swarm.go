package harvest

import (
	"fmt"
	"net/url"
	"sync"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

type BotMission struct {
	BotName  string   `json:"bot_name"`
	Clan     string   `json:"clan"`
	SeedURLs []string `json:"seed_urls"`
	MaxPages int      `json:"max_pages"`
}

type BotMissionResult struct {
	BotName      string        `json:"bot_name"`
	Clan         string        `json:"clan"`
	PagesCrawled int           `json:"pages_crawled"`
	AtomsSealed  int           `json:"atoms_sealed"`
	Records      []CrawledRecord `json:"records"`
}

type SwarmHarvestReport struct {
	TotalBots     int                `json:"total_bots"`
	TotalPages    int                `json:"total_pages"`
	TotalAtoms    int                `json:"total_atoms"`
	ElapsedSec    float64            `json:"elapsed_sec"`
	HeadSeq       uint64             `json:"head_seq"`
	HeadCRC32C    string             `json:"head_crc32c"`
	BotBreakdown  []BotMissionResult `json:"bot_breakdown"`
}

// DefaultStrategicMissions returns 6 high-value Clan Crawler Bot missions targeting
// Systems Engineering, Quantum Annealing, DoD/Aerospace Resilience, Accessibility,
// Post-Quantum Cryptography, and Critical Infrastructure Corridors.
func DefaultStrategicMissions() []BotMission {
	gh := "https://github.com"
	swh := "https://softwareheritage.org"
	oa := "https://openalex.org"
	ax := "http://arxiv.org:"

	return []BotMission{
		{
			BotName: "OBSIDIAN-SYS-BOT",
			Clan:    "Obsidian Silicon Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("io_uring lock-free storage engine"),
				gh + url.QueryEscape("deterministic simulation testing database"),
				swh + "tigerbeetle/?limit=5",
			},
			MaxPages: 3,
		},
		{
			BotName: "THUNDERBIRD-QPU-BOT",
			Clan:    "Thunderbird Quantum Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("quantum annealing qubo solver"),
				ax + url.QueryEscape("path integral monte carlo quantum annealing"),
				oa + url.QueryEscape("quantum annealing Ising model optimization"),
			},
			MaxPages: 3,
		},
		{
			BotName: "IRONWOOD-DEF-BOT",
			Clan:    "Ironwood Resilience Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("tla+ formal verification distributed consensus"),
				oa + url.QueryEscape("real-time avionics deterministic fault tolerance"),
				ax + url.QueryEscape("byzantine fault tolerant state machine replication"),
			},
			MaxPages: 3,
		},
		{
			BotName: "CEDAR-ACCESS-BOT",
			Clan:    "Cedar & Dignity Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("screen reader accessibility aria pdf-ua"),
				oa + url.QueryEscape("assistive technology screen reader latency ergonomics"),
			},
			MaxPages: 2,
		},
		{
			BotName: "SOVEREIGN-PQC-BOT",
			Clan:    "Sovereign Boundary & OCAP Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("post-quantum cryptography lattice rust c"),
				oa + url.QueryEscape("indigenous data sovereignty OCAP governance"),
			},
			MaxPages: 2,
		},
		{
			BotName: "SALISH-CORRIDOR-BOT",
			Clan:    "Salish Corridor & Commons Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("ads-b ais telemetry decoder rust go"),
				gh + url.QueryEscape("nixos flake reproducible infrastructure"),
				swh + "nixos/?limit=5",
			},
			MaxPages: 3,
		},
	}
}

// RunConcurrentBotSwarm executes all BotMissions in parallel across goroutines,
// sealing every retrieved API/web artifact into a single unbroken SingleLineageChain.
func RunConcurrentBotSwarm(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, missions []BotMission) SwarmHarvestReport {
	t0 := time.Now()
	if len(missions) == 0 {
		missions = DefaultStrategicMissions()
	}

	results := make([]BotMissionResult, len(missions))
	var wg sync.WaitGroup

	for i, m := range missions {
		wg.Add(1)
		go func(idx int, mission BotMission) {
			defer wg.Done()
			rep, _ := CrawlAndSeal(eng, chain, CrawlConfig{
				SeedURLs:     mission.SeedURLs,
				MaxPages:     mission.MaxPages,
				SameHostOnly: false,
				BotAgent:     fmt.Sprintf("EpiSysDB-%s/61.0 (+https://github.com)", mission.BotName),
			})
			results[idx] = BotMissionResult{
				BotName:      mission.BotName,
				Clan:         mission.Clan,
				PagesCrawled: rep.PagesCrawled,
				AtomsSealed:  rep.TotalAtoms,
				Records:      rep.Records,
			}
		}(i, m)
	}
	wg.Wait()

	totalPages, totalAtoms := 0, 0
	for _, r := range results {
		totalPages += r.PagesCrawled
		totalAtoms += r.AtomsSealed
	}
	seq, crc := chain.Head()

	return SwarmHarvestReport{
		TotalBots:    len(missions),
		TotalPages:   totalPages,
		TotalAtoms:   totalAtoms,
		ElapsedSec:   time.Since(t0).Seconds(),
		HeadSeq:      seq,
		HeadCRC32C:   fmt.Sprintf("0x%08X", crc),
		BotBreakdown: results,
	}
}
