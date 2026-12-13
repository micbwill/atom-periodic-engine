//go:build js && wasm

package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/bits"
	"math/rand"
	"syscall/js"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

func runPQCBench(_ js.Value, args []js.Value) any {
	t0 := time.Now()
	secret := "EAST-VANCOUVER-OCAP-SECRET-2026"
	if len(args) > 0 && args[0].String() != "" {
		secret = args[0].String()
	}
	tamper := len(args) > 1 && args[1].Bool()

	dk, ek, err := crypto.GenerateMLKEM768Keypair()
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	frame, err := crypto.SealWithMLKEM768(ek, []byte(secret))
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	if tamper {
		frame.SealedPayload[0] ^= 0xFF
	}
	opened, openErr := crypto.OpenWithMLKEM768(dk, frame)
	elapsedUs := time.Since(t0).Microseconds()

	status := "AUTHENTICATED_DECRYPT_OK"
	recovered := string(opened)
	if openErr != nil {
		status = "TAMPER_DETECTED_REJECTED: " + openErr.Error()
		recovered = "[BLOCKED BY AES-256-GCM]"
	}
	return map[string]any{
		"algorithm":     frame.Algorithm,
		"kem_ct_prefix": hex.EncodeToString(frame.KEMCiphertext[:16]) + "...",
		"status":        status,
		"recovered":     recovered,
		"latency_us":    elapsedUs,
	}
}

func runQuantumWASM(_ js.Value, _ []js.Value) any {
	t0 := time.Now()
	const n = 64
	const slices = 8
	const sweeps = 250
	rng := rand.New(rand.NewSource(0x51A7E256))

	var posMask, negMask [n]uint64
	var lin [n]int
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			lin[i] = -2
		} else {
			lin[i] = 1
		}
		if i+1 < n {
			posMask[i] |= 1 << uint(i+1)
			posMask[i+1] |= 1 << uint(i)
		}
		if i+8 < n {
			negMask[i] |= 1 << uint(i+8)
			negMask[i+8] |= 1 << uint(i)
		}
	}

	var rep [slices]uint64
	var eng [slices]int
	bestE := math.MaxInt
	for m := 0; m < slices; m++ {
		rep[m] = rng.Uint64()
		e := 0
		for i := 0; i < n; i++ {
			if (rep[m]>>uint(i))&1 == 1 {
				e += lin[i]
				if i+1 < n && (rep[m]>>uint(i+1))&1 == 1 {
					e++
				}
				if i+8 < n && (rep[m]>>uint(i+8))&1 == 1 {
					e--
				}
			}
		}
		eng[m] = e
		if e < bestE {
			bestE = e
		}
	}

	tunnels := 0
	for s := 0; s < sweeps; s++ {
		for m := 0; m < slices; m++ {
			for i := 0; i < n; i++ {
				cur := (rep[m] >> uint(i)) & 1
				d := lin[i] + bits.OnesCount64(rep[m]&posMask[i]) - bits.OnesCount64(rep[m]&negMask[i])
				if cur == 1 {
					d = -d
				}
				if d <= 0 || rng.Float64() < 0.05 {
					rep[m] ^= 1 << uint(i)
					eng[m] += d
					if eng[m] < bestE {
						bestE = eng[m]
					}
				}
			}
		}
		q := rng.Intn(n)
		sumD := 0
		var ds [slices]int
		for m := 0; m < slices; m++ {
			cur := (rep[m] >> uint(q)) & 1
			d := lin[q] + bits.OnesCount64(rep[m]&posMask[q]) - bits.OnesCount64(rep[m]&negMask[q])
			if cur == 1 {
				d = -d
			}
			ds[m] = d
			sumD += d
		}
		if sumD <= 0 {
			tunnels++
			for m := 0; m < slices; m++ {
				rep[m] ^= 1 << uint(q)
				eng[m] += ds[m]
				if eng[m] < bestE {
					bestE = eng[m]
				}
			}
		}
	}
	ms := float64(time.Since(t0).Microseconds()) / 1000.0
	if ms <= 0 {
		ms = 0.01
	}
	evals := float64(n * slices * sweeps)
	return map[string]any{
		"qubits":        n,
		"best_energy":   bestE,
		"tunnel_events": tunnels,
		"elapsed_ms":    fmt.Sprintf("%.2f ms", ms),
		"rate_mevals":   fmt.Sprintf("%.2f M evals/s", (evals/(ms/1000.0))/1e6),
	}
}

func runDefenseDemo(_ js.Value, _ []js.Value) any {
	g := ledger.NewDefenseGuard(map[uint32]uint64{1: 10000, 2: 0}, 3, 5000)
	_ = g.ExecuteGuardedTransfer(1, 1, 2, 1500)
	_ = g.ExecuteGuardedTransfer(2, 1, 2, 1500)
	_ = g.ExecuteGuardedTransfer(3, 1, 2, 1500)
	trip := g.ExecuteGuardedTransfer(4, 1, 2, 1500)

	v := wal.NewTTLVault()
	v.Store("browser-ephemeral", []byte("ZERO-RETENTION-TOKEN"), 1)
	scrubbed := v.AdvanceEpoch(1)

	raw, _ := json.Marshal(map[string]any{
		"conservation_supply": g.TotalSupply,
		"tripwire_tripped":    g.Tripped,
		"tripwire_reason":     trip.Error(),
		"ram_secrets_purged":  scrubbed,
	})
	return string(raw)
}

func main() {
	js.Global().Set("wasmRunPQC", js.FuncOf(runPQCBench))
	js.Global().Set("wasmRunQuantum", js.FuncOf(runQuantumWASM))
	js.Global().Set("wasmRunDefense", js.FuncOf(runDefenseDemo))
	select {}
}
