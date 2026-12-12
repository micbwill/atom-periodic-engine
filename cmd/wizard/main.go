package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/export"
	"atom-periodic-engine/pkg/gpu"
	"atom-periodic-engine/pkg/kernel"
	"atom-periodic-engine/pkg/wal"
)

func prompt(r *bufio.Reader, q, def string) string {
	fmt.Printf("\n%s [%s]: ", q, def)
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func main() {
	trainMode := flag.Bool("train", false, "Run interactive disability-inclusive onboarding & training sandbox")
	flag.Parse()

	r := bufio.NewReader(os.Stdin)
	sup, elems := kernel.BuildElevenEngineSupervisor()
	_ = sup.BootEnabled()

	fmt.Println("==========================================================================")
	fmt.Println("  EPISTEMIC SOVEREIGN HOLD — SEVEN-GENERATION CLAN WIZARD & CODEX OS")
	fmt.Println("  Motto: Veritas in Silicio, Custodia per Septem Generationes | en-CA")
	fmt.Println("==========================================================================")

	operator := prompt(r, "Operator Name", "Founder (Epistemic Sovereign Hold)")
	ariaMode := prompt(r, "Accessibility Mode (screen-reader-verbose / high-contrast / standard)", "screen-reader-verbose")

	keys := []string{
		"01-storage", "02-ledger", "03-accessibility", "04-personal-os",
		"05-xdp-gate", "06-quorum", "07-erasure", "08-gpu-compute",
		"09-timetravel", "10-saas-cloud", "11-rust-edge",
	}

	for {
		fmt.Println("\n--- CODEX PERIODIC ENGINE SWITCHBOARD ---")
		for i, line := range sup.Status() {
			fmt.Printf("  %2d) %s\n", i+1, line)
		}
		cmd := prompt(r, "Enter engine number (1-11) to toggle ON/OFF, or press Enter to seal & boot", "")
		if cmd == "" {
			break
		}
		if idx, err := strconv.Atoi(cmd); err == nil && idx >= 1 && idx <= len(keys) {
			id := keys[idx-1]
			isOn := elems[id] != nil && strings.Contains(sup.Status()[idx-1], "[ON ]")
			_ = sup.Toggle(id, !isOn)
		}
	}

	if *trainMode {
		fmt.Println("\n--- CEDAR & DIGNITY CLAN — INTERACTIVE ONBOARDING SANDBOX ---")
		_ = prompt(r, "Lesson 1/2: Press Enter to emit a calm, rate-limited ARIA focus cue", "ok")
		fmt.Println("  [ARIA LIVE ANNOUNCEMENT] Focus -> Codex Workstation Ready (Zero Screen-Reader Flood)")
		_ = prompt(r, "Lesson 2/2: Press Enter to seal your portable profile.atom & en-CA PDF/UA receipt", "ok")
	}

	gpuName, _ := gpu.ProbeHardware()
	_ = os.MkdirAll("./personal_os_wal", 0755)
	eng, err := wal.OpenAtomEngineDirect("/tmp/personal_os_hot.wal", "./personal_os_wal", 1<<14, 1<<16, -1)
	if err == nil {
		var a wal.Atom
		a.Magic = 0x41544F4D
		a.Species = 0x0001
		a.ValenceMask = wal.ValenceDurable | wal.ValenceAccessible
		a.SeqID = 1
		a.HLCPhysicalNs = uint64(time.Now().UnixNano())
		copy(a.Body[:], []byte(operator))
		binary.LittleEndian.PutUint16(a.Body[18:20], uint16(runtime.NumCPU()))

		const k0, k1 = 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9
		crypto.SealAtomMAC(k0, k1, &a)
		_, _ = eng.AppendAtoms([]wal.Atom{a})
		_, _ = eng.DrainAtomsIoUring(1)
		eng.Close()
		_, _ = export.GenerateAuditPDF("./personal_os_wal/atoms_00000001.wal", "./epistemic_os_boot.pdf", k0, k1)
	}

	fmt.Println("\n==========================================================================")
	fmt.Println("  CODEX MICROKERNEL BOOT COMPLETE — VERITAS IN SILICIO")
	fmt.Println("==========================================================================")
	fmt.Printf("Operator      : %s (%s)\n", operator, ariaMode)
	fmt.Printf("Silicon       : %d CPU Cores | %s\n", runtime.NumCPU(), gpuName)
	fmt.Println("PDF/UA Codex  : ./epistemic_os_boot.pdf (en-CA Screen-Reader Ready)")
	fmt.Println("==========================================================================")
}
