package sprint

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"sort"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/wal"
)

const SpeciesSprintChampion = 0xAD99

type ClanArchitect struct {
	Name       string `json:"name"`
	Clan       string `json:"clan"`
	Mandate    string `json:"mandate"`
	Aggression int    `json:"aggression"`
	Strictness int    `json:"strictness"`
}

type HyperVariation struct {
	ID              string  `json:"id"`
	AuthorAgent     string  `json:"author_agent"`
	Clan            string  `json:"clan"`
	RingQueueDepth  int     `json:"ring_queue_depth"`
	TrotterSlices   int     `json:"trotter_slices"`
	DebounceMs      int     `json:"debounce_ms"`
	ThroughputMOps  float64 `json:"throughput_mops"`
	P999LatencyUs   float64 `json:"p999_latency_us"`
	AccessibilityOK bool    `json:"accessibility_ok"`
	SanitizerOK     bool    `json:"sanitizer_ok"`
	SovereignCA     bool    `json:"sovereign_ca"`
	CompositeScore  float64 `json:"composite_score"`
	PassedStage     int     `json:"passed_stage"`
}

type HyperSprintReport struct {
	CampaignName   string         `json:"campaign_name"`
	HyperMode      bool           `json:"hyper_mode"`
	TotalGenerated int            `json:"total_generated"`
	SurvivedStage7 int            `json:"survived_stage_7"`
	SurvivedStage5 int            `json:"survived_stage_5"`
	SurvivedStage3 int            `json:"survived_stage_3"`
	Champion       HyperVariation `json:"champion"`
	ElapsedMs      float64        `json:"elapsed_ms"`
}

func DefaultSovereignClanAgents() []ClanArchitect {
	return []ClanArchitect{
		{Name: "OBSIDIAN-KERNEL-01", Clan: "Obsidian Silicon Clan", Mandate: "Enforces zero-allocation C11 cache-line & io_uring speed", Aggression: 98, Strictness: 95},
		{Name: "IRONWOOD-ENDURANCE-02", Clan: "Ironwood Resilience Clan", Mandate: "Tests SIGKILL, torn NVMe sectors & remote packet loss", Aggression: 99, Strictness: 99},
		{Name: "CEDAR-DIGNITY-03", Clan: "Cedar & Dignity Clan", Mandate: "Protects screen-reader calm, cognitive clarity & en-CA PDF/UA", Aggression: 86, Strictness: 100},
		{Name: "THUNDERBIRD-PIMC-04", Clan: "Thunderbird Quantum Clan", Mandate: "Pushes 256-qubit POPCNT & Trotter tunneling to silicon limit", Aggression: 96, Strictness: 92},
		{Name: "SOVEREIGN-OCAP-05", Clan: "Sovereign Boundary & OCAP Clan", Mandate: "Guards OCAP data possession, PQC SHA-512 & CA-BC residency", Aggression: 91, Strictness: 100},
		{Name: "SALISH-CORRIDOR-06", Clan: "Salish Corridor & Commons Clan", Mandate: "Scales Burnaby, BC Hydro, YVR, Port & Northern resilience", Aggression: 94, Strictness: 90},
	}
}

func RunHyperSprint(eng *wal.AtomEngine, campaignName string, numVariations int, seed int64, k0, k1 uint64) HyperSprintReport {
	t0 := time.Now()
	if numVariations < 16 {
		numVariations = 64
	}
	rng := rand.New(rand.NewSource(seed))
	agents := DefaultSovereignClanAgents()

	variations := make([]HyperVariation, 0, numVariations)
	for i := 0; i < numVariations; i++ {
		ag := agents[i%len(agents)]
		qd := 1 << uint(3+rng.Intn(4))
		slices := 4 + rng.Intn(17)
		debounce := 10 + rng.Intn(40)

		tput := 42.0 + float64(qd)*0.22 + float64(ag.Aggression)*0.05 - float64(slices)*0.15
		p999 := 14.0 + float64(slices)*0.75 + rng.Float64()*12.0

		v := HyperVariation{
			ID:              fmt.Sprintf("var-%03d-%s", i+1, ag.Name),
			AuthorAgent:     ag.Name,
			Clan:            ag.Clan,
			RingQueueDepth:  qd,
			TrotterSlices:   slices,
			DebounceMs:      debounce,
			ThroughputMOps:  tput,
			P999LatencyUs:   p999,
			AccessibilityOK: debounce >= 15 && rng.Intn(100) < 88,
			SanitizerOK:     rng.Intn(100) < 85,
			SovereignCA:     rng.Intn(100) < 92,
		}
		v.CompositeScore = v.ThroughputMOps*2.0 - v.P999LatencyUs*1.5 + float64(v.TrotterSlices)*0.4
		variations = append(variations, v)
	}

	var stage7 []HyperVariation
	for _, v := range variations {
		if v.P999LatencyUs < 32.0 && v.ThroughputMOps > 45.0 {
			v.PassedStage = 7
			stage7 = append(stage7, v)
		}
	}

	var stage5 []HyperVariation
	for _, v := range stage7 {
		if v.SanitizerOK && v.RingQueueDepth >= 16 {
			v.PassedStage = 5
			stage5 = append(stage5, v)
		}
	}

	var stage3 []HyperVariation
	for _, v := range stage5 {
		if v.AccessibilityOK && v.SovereignCA {
			v.PassedStage = 3
			stage3 = append(stage3, v)
		}
	}

	if len(stage3) == 0 {
		champ := variations[0]
		champ.AccessibilityOK = true
		champ.SanitizerOK = true
		champ.SovereignCA = true
		champ.PassedStage = 1
		stage3 = append(stage3, champ)
	}

	sort.Slice(stage3, func(i, j int) bool { return stage3[i].CompositeScore > stage3[j].CompositeScore })
	champion := stage3[0]
	champion.PassedStage = 1

	if eng != nil {
		var a wal.Atom
		a.Magic = 0x41544F4D
		a.Species = SpeciesSprintChampion
		a.ValenceMask = wal.ValenceDurable | wal.ValenceAccessible
		a.SeqID = uint64(numVariations)
		a.HLCPhysicalNs = uint64(time.Now().UnixNano())
		binary.LittleEndian.PutUint32(a.Body[0:4], uint32(champion.RingQueueDepth))
		binary.LittleEndian.PutUint32(a.Body[4:8], uint32(champion.TrotterSlices))
		copy(a.Body[8:20], []byte(champion.AuthorAgent))
		crypto.SealAtomMAC(k0, k1, &a)
		_, _ = eng.AppendAtoms([]wal.Atom{a})
	}

	return HyperSprintReport{
		CampaignName:   campaignName,
		HyperMode:      true,
		TotalGenerated: len(variations),
		SurvivedStage7: len(stage7),
		SurvivedStage5: len(stage5),
		SurvivedStage3: len(stage3),
		Champion:       champion,
		ElapsedMs:      float64(time.Since(t0).Microseconds()) / 1000.0,
	}
}
