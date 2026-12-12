# Bash / Zsh Tab Completion for ep, epistemic & make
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
