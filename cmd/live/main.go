package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/spatial"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		k0      = uint64(0x9E3779B97F4A7C15)
		k1      = uint64(0xBF58476D1CE4E5B9)
		coldDir = "./live_atoms"
		hotPath = "/tmp/live_lattice.wal"
		addr    = ":8080"
	)

	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)
	_ = wal.PinWorker(0, 0)

	eng, err := wal.OpenAtomEngine(hotPath, coldDir, 1<<16, 1<<18, -1)
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	hub := spatial.NewLiveSpatialHub(coldDir, k0, k1)
	hub.Engine = eng

	go func() {
		batch := make([]wal.Atom, 16)
		for {
			for i := range batch {
				seq := hub.NextSeq.Add(1)
				batch[i].Magic = 0x41544F4D
				batch[i].Species = uint16((seq % 3) + 1)
				batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated | wal.ValenceAccessible
				batch[i].SeqID = seq
				binary.LittleEndian.PutUint64(batch[i].Body[0:8], seq*100)
				crypto.SealAtomMAC(k0, k1, &batch[i])
			}
			_, _ = eng.AppendAtoms(batch)
			_, _ = eng.DrainAtoms(1)
			hub.PublishAtoms(batch)
			time.Sleep(50 * time.Millisecond)
		}
	}()

	fmt.Printf("=== ATOM PERIODIC ENGINE LIVE VR/AR & PDF SERVER ===\n")
	fmt.Printf("WebXR 3D Lattice UI : http://localhost%s/xr_lattice.html\n", addr)
	fmt.Printf("Live PDF Audit Cert : http://localhost%s/audit.pdf\n", addr)
	log.Fatal(http.ListenAndServe(addr, hub.Handler("./web")))
}
