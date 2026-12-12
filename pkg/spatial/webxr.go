package spatial

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"

	"atom-periodic-engine/pkg/wal"
)

// SpatialAtomNode maps a 64-byte Atom into 3D VR/AR space with AAA accessibility metadata.
type SpatialAtomNode struct {
	SeqID      uint64     `json:"seq_id"`
	Species    uint16     `json:"species"`
	Position   [3]float64 `json:"pos"`        // [X, Y, Z] meters in VR/AR room space
	ColorHex   string     `json:"color"`      // Valence-mapped visual encoding
	SpatialCue string     `json:"aria_label"` // Screen-reader / spatial-audio description
}

// ProjectToSpatialLattice converts an Atom slice into a 3D cylindrical helix for WebXR/VisionOS.
func ProjectToSpatialLattice(atoms []wal.Atom) []SpatialAtomNode {
	nodes := make([]SpatialAtomNode, 0, len(atoms))
	for _, a := range atoms {
		theta := float64(a.SeqID%64) * (2.0 * math.Pi / 64.0)
		radius := 1.5
		x := radius * math.Cos(theta)
		z := (radius * math.Sin(theta)) - 2.5 // Centered 2.5m in front of headset
		y := 0.5 + float64(a.SeqID/64)*0.08

		color := "#38bdf8" // Default Durable cyan
		if (a.ValenceMask & wal.ValenceAccessible) != 0 {
			color = "#f59e0b" // Accessible focus amber
		} else if (a.ValenceMask & wal.ValenceFederated) != 0 {
			color = "#10b981" // Federated emerald
		}

		val := binary.LittleEndian.Uint64(a.Body[0:8])
		nodes = append(nodes, SpatialAtomNode{
			SeqID:      a.SeqID,
			Species:    a.Species,
			Position:   [3]float64{math.Round(x*1000) / 1000, math.Round(y*1000) / 1000, math.Round(z*1000) / 1000},
			ColorHex:   color,
			SpatialCue: "Atom sequence " + itoa(a.SeqID) + " value " + itoa(val),
		})
	}
	return nodes
}

func ExportSpatialSceneJSON(atoms []wal.Atom, outPath string) error {
	scene := ProjectToSpatialLattice(atoms)
	data, err := json.MarshalIndent(scene, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, data, 0644)
}

func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
