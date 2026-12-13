//go:build js && wasm

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/bits"
	mrand "math/rand"
	"runtime"
	"syscall/js"
	"time"
)

func runPQCBench(_ js.Value, args []js.Value) any {
	t0 := time.Now()
	secret := "EAST-VANCOUVER-OCAP-SECRET-2026"
	if len(args) > 0 && args[0].String() != "" {
		secret = args[0].String()
	}
	tamper := len(args) > 1 && args[1].Bool()

	dk, _ := mlkem.GenerateKey768()
	ss, kemCT := dk.EncapsulationKey().Encapsulate()
	k := sha256.Sum256(ss)
	blk, _ := aes.NewCipher(k[:])
	gcm, _ := cipher.NewGCM(blk)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = io.ReadFull(rand.Reader, nonce)
	sealed := gcm.Seal(nil, nonce, []byte(secret), kemCT)
	if tamper {
		sealed[0] ^= 0xFF
	}
	ss2, _ := dk.Decapsulate(kemCT)
	k2 := sha256.Sum256(ss2)
	blk2, _ := aes.NewCipher(k2[:])
	gcm2, _ := cipher.NewGCM(blk2)
	opened, openErr := gcm2.Open(nil, nonce, sealed, kemCT)

	status, recovered := "AUTHENTICATED_DECRYPT_OK", string(opened)
	if openErr != nil {
		status = "TAMPER_DETECTED_REJECTED: " + openErr.Error()
		recovered = "[BLOCKED BY AES-256-GCM]"
	}
	return map[string]any{
		"algorithm":     "NIST-FIPS-203-ML-KEM-768+AES-256-GCM",
		"kem_ct_prefix": hex.EncodeToString(kemCT[:16]) + "...",
		"status":        status, "recovered": recovered,
		"latency_us": time.Since(t0).Microseconds(),
	}
}

func runQuantumWASM(_ js.Value, _ []js.Value) any {
	t0 := time.Now()
	const n, slices, sweeps = 64, 8, 250
	rng := mrand.New(mrand.NewSource(0x51A7E256))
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
	for m := 0; m < slices; m++ {
		rep[m] = rng.Uint64()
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
				}
			}
		}
		q := rng.Intn(n)
		sumD := 0
		for m := 0; m < slices; m++ {
			cur := (rep[m] >> uint(q)) & 1
			d := lin[q] + bits.OnesCount64(rep[m]&posMask[q]) - bits.OnesCount64(rep[m]&negMask[q])
			if cur == 1 {
				d = -d
			}
			sumD += d
		}
		if sumD <= 0 {
			tunnels++
			for m := 0; m < slices; m++ {
				rep[m] ^= 1 << uint(q)
			}
		}
	}
	bestE := math.MaxInt
	for m := 0; m < slices; m++ {
		e := 0
		for i := 0; i < n; i++ {
			if (rep[m]>>uint(i))&1 == 1 {
				e += lin[i] + bits.OnesCount64(rep[m]&posMask[i])/2 - bits.OnesCount64(rep[m]&negMask[i])/2
			}
		}
		if e < bestE {
			bestE = e
		}
	}
	ms := float64(time.Since(t0).Microseconds()) / 1000.0
	if ms <= 0 {
		ms = 0.01
	}
	return map[string]any{
		"qubits": n, "best_energy": bestE, "tunnel_events": tunnels,
		"elapsed_ms":  fmt.Sprintf("%.2f ms", ms),
		"rate_mevals": fmt.Sprintf("%.2f M evals/s", (float64(n*slices*sweeps)/(ms/1000.0))/1e6),
	}
}

func runDefenseDemo(_ js.Value, _ []js.Value) any {
	bal1, bal2, ops, maxOps, tripReason := uint64(10000), uint64(0), 0, 3, ""
	for tx := 1; tx <= 4; tx++ {
		if ops+1 > maxOps {
			tripReason = fmt.Sprintf("circuit_breaker_tripped: velocity_ops_exceeded(%d > %d)", ops+1, maxOps)
			break
		}
		bal1 -= 1500
		bal2 += 1500
		ops++
	}
	buf := []byte("ZERO-RETENTION-OCAP-TOKEN")
	for i := range buf {
		buf[i] = 0
	}
	runtime.KeepAlive(buf)
	raw, _ := json.Marshal(map[string]any{
		"conservation_supply": bal1 + bal2, "tripwire_tripped": tripReason != "",
		"tripwire_reason": tripReason, "ram_bytes_scrubbed": len(buf),
	})
	return string(raw)
}

func main() {
	js.Global().Set("wasmRunPQC", js.FuncOf(runPQCBench))
	js.Global().Set("wasmRunQuantum", js.FuncOf(runQuantumWASM))
	js.Global().Set("wasmRunDefense", js.FuncOf(runDefenseDemo))
	select {}
}
