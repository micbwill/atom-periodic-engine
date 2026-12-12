package harvest

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"sync"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

type BotMission struct {
	BotName  string   `json:"bot_name"`
	Clan     string   `json:"clan"`
	SeedURLs []string `json:"seed_urls"`
}

type BotMissionResult struct {
	BotName      string          `json:"bot_name"`
	Clan         string          `json:"clan"`
	PagesCrawled int             `json:"pages_crawled"`
	AtomsSealed  int             `json:"atoms_sealed"`
	Records      []CrawledRecord `json:"records"`
}

type SwarmHarvestReport struct {
	TotalBots       int                `json:"total_bots"`
	TotalPages      int                `json:"total_pages"`
	TotalAtoms      int                `json:"total_atoms"`
	ElapsedSec      float64            `json:"elapsed_sec"`
	HeadSeq         uint64             `json:"head_seq"`
	HeadCRC32C      string             `json:"head_crc32c"`
	DiscoveredRepos []string           `json:"discovered_repos"`
	BotBreakdown    []BotMissionResult `json:"bot_breakdown"`
}

var ghRepoRegex = regexp.MustCompile(`https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)

func DefaultStrategicMissions() []BotMission {
	gh := "https://github.com"
	swh := "https://softwareheritage.org"
	oa := "https://openalex.org"
	ax := "http://arxiv.org:"
	cr := "https://crossref.org"

	return []BotMission{
		{
			BotName: "OBSIDIAN-KERNEL-01",
			Clan:    "Obsidian Silicon Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("io_uring lock-free storage"),
				gh + url.QueryEscape("zero-copy ring buffer c11"),
				cr + url.QueryEscape("io_uring NVMe storage latency"),
			},
		},
		{
			BotName: "OBSIDIAN-SWH-02",
			Clan:    "Obsidian Silicon Clan",
			SeedURLs: []string{
				"https://softwareheritage.org",
				swh + "tigerbeetle/?limit=5",
				swh + "disruptor/?limit=5",
			},
		},
		{
			BotName: "THUNDERBIRD-QPU-01",
			Clan:    "Thunderbird Quantum Clan",
			SeedURLs: []string{
				ax + url.QueryEscape("path integral monte carlo quantum annealing"),
				ax + url.QueryEscape("qubo ising parallel tempering"),
				oa + url.QueryEscape("quantum annealing transverse field tunneling"),
			},
		},
		{
			BotName: "THUNDERBIRD-OPTIM-02",
			Clan:    "Thunderbird Quantum Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("quantum annealing qubo solver"),
				gh + url.QueryEscape("simulated bifurcation ising gpu"),
				swh + "dwave/?limit=5",
			},
		},
		{
			BotName: "IRONWOOD-DOD-01",
			Clan:    "Ironwood Resilience Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("tla+ formal verification consensus"),
				gh + url.QueryEscape("deterministic simulation testing fault"),
				oa + url.QueryEscape("ARINC-653 real-time avionics deterministic"),
			},
		},
		{
			BotName: "IRONWOOD-SPACE-02",
			Clan:    "Ironwood Resilience Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("nasa cfs flight software fault tolerant"),
				ax + url.QueryEscape("byzantine fault tolerant state machine replication"),
				cr + url.QueryEscape("Reed-Solomon erasure coding zero-RTT"),
			},
		},
		{
			BotName: "CEDAR-W3C-01",
			Clan:    "Cedar & Dignity Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("screen reader accessibility aria pdf-ua"),
				oa + url.QueryEscape("assistive technology screen reader ergonomics"),
			},
		},
		{
			BotName: "CEDAR-CANADA-02",
			Clan:    "Cedar & Dignity Clan",
			SeedURLs: []string{
				oa + url.QueryEscape("Accessible Canada Act digital accessibility"),
				cr + url.QueryEscape("ISO 14289 PDF/UA assistive document"),
			},
		},
		{
			BotName: "SOVEREIGN-NIST-01",
			Clan:    "Sovereign Boundary & OCAP Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("post-quantum cryptography ml-kem lattice"),
				ax + url.QueryEscape("post-quantum lattice cryptography hardware"),
			},
		},
		{
			BotName: "SOVEREIGN-OCAP-02",
			Clan:    "Sovereign Boundary & OCAP Clan",
			SeedURLs: []string{
				oa + url.QueryEscape("Indigenous data sovereignty OCAP governance"),
				cr + url.QueryEscape("First Nations OCAP data stewardship"),
			},
		},
		{
			BotName: "SALISH-TRANSIT-01",
			Clan:    "Salish Corridor & Commons Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("ads-b ais telemetry decoder rust go"),
				gh + url.QueryEscape("synchrophasor C37.118 smart grid"),
				oa + url.QueryEscape("positive train control maritime AIS"),
			},
		},
		{
			BotName: "SALISH-NIX-02",
			Clan:    "Salish Corridor & Commons Clan",
			SeedURLs: []string{
				gh + url.QueryEscape("nixos flake reproducible infrastructure"),
				swh + "nixos/?limit=5",
			},
		},
	}
}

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
			// Strictly fetch exact API endpoints (MaxPages == len(SeedURLs)) so bots never stall on HTML link recursion
			rep, _ := CrawlAndSeal(eng, chain, CrawlConfig{
				SeedURLs:     mission.SeedURLs,
				MaxPages:     len(mission.SeedURLs),
				SameHostOnly: false,
				BotAgent:     fmt.Sprintf("EpiSysDB-%s/62.0 (+https://github.com)", mission.BotName),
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

	repoSet := make(map[string]bool)
	totalPages, totalAtoms := 0, 0
	for _, r := range results {
		totalPages += r.PagesCrawled
		totalAtoms += r.AtomsSealed
		for _, rec := range r.Records {
			for _, match := range ghRepoRegex.FindAllString(rec.URL, -1) {
				repoSet[match] = true
			}
		}
	}

	var repos []string
	for k := range repoSet {
		repos = append(repos, k)
	}
	sort.Strings(repos)

	seq, crc := chain.Head()
	return SwarmHarvestReport{
		TotalBots:       len(missions),
		TotalPages:      totalPages,
		TotalAtoms:      totalAtoms,
		ElapsedSec:      time.Since(t0).Seconds(),
		HeadSeq:         seq,
		HeadCRC32C:      fmt.Sprintf("0x%08X", crc),
		DiscoveredRepos: repos,
		BotBreakdown:    results,
	}
}
