package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/export"
	"atom-periodic-engine/pkg/spatial"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		k0      = uint64(0x9E3779B97F4A7C15)
		k1      = uint64(0xBF58476D1CE4E5B9)
		coldDir = "./enterprise_atoms"
		hotPath = "/tmp/enterprise.wal"
	)

	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)
	_ = wal.PinWorker(0, 0)

	eng, err := wal.OpenAtomEngine(hotPath, coldDir, 1<<16, 1<<18, -1)
	if err != nil {
		log.Fatal(err)
	}

	atoms := make([]wal.Atom, 256)
	for i := range atoms {
		atoms[i].Magic = 0x41544F4D
		atoms[i].Species = uint16((i % 3) + 1)
		atoms[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
		if i%16 == 0 {
			atoms[i].ValenceMask |= wal.ValenceAccessible
		}
		atoms[i].SeqID = uint64(i + 1)
		binary.LittleEndian.PutUint64(atoms[i].Body[0:8], uint64((i+1)*10))
		crypto.SealAtomMAC(k0, k1, &atoms[i])
	}

	if _, err := eng.AppendAtoms(atoms); err != nil {
		log.Fatal(err)
	}
	eng.Close()

	segs, _ := filepath.Glob(filepath.Join(coldDir, "atoms_*.wal"))

	// 1. Export Legacy Compliance PDF Audit Certificate
	verified, err := export.GenerateAuditPDF(segs[0], "./audit_certificate.pdf", k0, k1)
	if err != nil {
		log.Fatal(err)
	}

	// 2. Export WebXR / AR Spatial 3D Lattice Scene
	if err := spatial.ExportSpatialSceneJSON(atoms, "./web/spatial_scene.json"); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("=== ENTERPRISE COMPLIANCE PDF & VR/AR PROJECTION PASS ===\n")
	fmt.Printf("[PDF AUDIT] Generated ./audit_certificate.pdf (%d SipHash-authenticated Atoms)\n", verified)
	fmt.Printf("[VR/AR XR]  Exported ./web/spatial_scene.json (256 3D spatial nodes + ARIA cues)\n")
	_ = os.RemoveAll(coldDir)
}
