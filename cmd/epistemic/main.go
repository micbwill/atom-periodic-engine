package main

import (
	"fmt"
	"os"
	"strings"

	"atom-periodic-engine/pkg/council"
	"atom-periodic-engine/pkg/fabric"
	"atom-periodic-engine/pkg/molecules"
	"atom-periodic-engine/pkg/shorthand"
	"atom-periodic-engine/pkg/sprint"
)

func main() {
	if len(os.Args) < 2 {
		printHelp()
		return
	}

	syn := molecules.NewSynthesizer()
	arg := os.Args[1]

	switch arg {
	case "map", "shorthand":
		for _, e := range shorthand.Catalog() {
			fmt.Printf("%-6s -> %-18s | %-38s | %s\n", e.Code, e.Name, e.Target, e.Description)
		}
	case "molecules", "mols":
		for _, m := range syn.List() {
			fmt.Printf("%-40s | %-22s | %d elements\n", m.ID, m.Jurisdiction, len(m.Elements))
		}
	case "synthesize", "syn":
		if len(os.Args) < 3 {
			fmt.Println("Usage: ep syn <shorthand_or_molecule_id>")
			os.Exit(1)
		}
		target := os.Args[2]
		if entry, err := shorthand.Resolve(target); err == nil && strings.HasPrefix(entry.Target, "ca.epistemic/") {
			target = entry.Target
		}
		spec, err := syn.Synthesize(target)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[OK] Synthesized %s (%d elements active)\n", spec.Name, len(spec.Elements))
	case "fabric", "fab":
		fab, _ := fabric.BuildBritishColumbiaFabric(syn)
		raw, _ := fab.TopologyJSON()
		fmt.Println(string(raw))
	case "council", "con":
		v := council.EvaluateSeats(council.DefaultUnanimousSeats())
		fmt.Println(council.Summary(v))
	case "sprint", "hyp":
		rep := sprint.RunHyperSprint(nil, "CLI-CLAN-HYPER-SPRINT", 128, 20261212, 0x1111, 0x2222)
		fmt.Printf("Champion: %s (%s) | %.2f M ops/s | p99.9=%.2fus\n",
			rep.Champion.ID, rep.Champion.Clan, rep.Champion.ThroughputMOps, rep.Champion.P999LatencyUs)
	case "completion":
		fmt.Print(bashCompletionScript)
	default:
		if entry, err := shorthand.Resolve(arg); err == nil {
			fmt.Printf("[%s | %s] Target: %s — %s\n", entry.Code, entry.Name, entry.Target, entry.Description)
			return
		}
		printHelp()
	}
}

func printHelp() {
	fmt.Println("ep (epistemic) — EpiSysDB & Epistemic Sovereign Hold Shorthand CLI (v52.0.0)")
	fmt.Println("Commands: map | mols | syn <code|id> | fab | con | hyp | <shorthand_code>")
}

const bashCompletionScript = `# Bash / Zsh Tab Completion for ep, epistemic & make
_epistemic_completions() {
    local cur prev
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"

    local cmds="map mols syn fab con hyp esdb tes mus sub emcp ecod hg dw ns yvr port grid full completion"
    local mols="hg dw ns yvr port grid full ca.epistemic/haida-gwaii-sandspit-edge ca.epistemic/burnaby-factory-edge ca.epistemic/dwave-zephyr-frontier ca.epistemic/corridor-port-vancouver ca.epistemic/corridor-yvr-aviation ca.epistemic/smart-grid-substation ca.epistemic/sovereign-cloud-full"

    if [ "$prev" = "syn" ] || [ "$prev" = "synthesize" ]; then
        COMPREPLY=( $(compgen -W "$mols" -- "$cur") )
        return 0
    fi
    COMPREPLY=( $(compgen -W "$cmds" -- "$cur") )
}

_episys_make_completions() {
    local cur targets
    cur="${COMP_WORDS[COMP_CWORD]}"
    targets="test sanitize tla fuzz bencharena compare e2e uringbench gpubench ledgerbench clusterledger quantum molecules fabric council sprint corridors temporal mcp outreach drip recover-drops wizard wizard-train docs flex media saas live completion"
    COMPREPLY=( $(compgen -W "$targets" -- "$cur") )
}

complete -F _epistemic_completions epistemic
complete -F _epistemic_completions ep
complete -F _episys_make_completions make
`
