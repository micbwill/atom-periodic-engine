package quantum

import (
	"encoding/binary"
	"math"
	"math/rand"

	"atom-periodic-engine/pkg/wal"
)

type QUBOCoupling struct {
	VarI   uint32  `json:"var_i"`
	VarJ   uint32  `json:"var_j"`
	Weight float64 `json:"weight"`
}

type QUBOResult struct {
	NumVariables  int        `json:"num_variables"`
	CouplingsRead int        `json:"couplings_read"`
	BestEnergy    float64    `json:"best_energy"`
	BestSample    []uint8    `json:"best_sample"`
	HyperMode     HyperState `json:"hyper_mode"`
	PQCSealSeqID  uint64     `json:"pqc_seal_seq_id"`
}

func EncodeQUBOAtom(seqID uint64, c QUBOCoupling) wal.Atom {
	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = SpeciesQPUJobDispatch
	a.ValenceMask = wal.ValenceDurable | wal.ValenceFederated
	a.SeqID = seqID
	binary.LittleEndian.PutUint32(a.Body[0:4], c.VarI)
	binary.LittleEndian.PutUint32(a.Body[4:8], c.VarJ)
	binary.LittleEndian.PutUint64(a.Body[8:16], math.Float64bits(c.Weight))
	return a
}

func DecodeQUBOAtom(a *wal.Atom) QUBOCoupling {
	return QUBOCoupling{
		VarI:   binary.LittleEndian.Uint32(a.Body[0:4]),
		VarJ:   binary.LittleEndian.Uint32(a.Body[4:8]),
		Weight: math.Float64frombits(binary.LittleEndian.Uint64(a.Body[8:16])),
	}
}

func SolveHybridQUBOStream(eng *wal.AtomEngine, atoms []wal.Atom, numVars, sweeps int, domainKey []byte) QUBOResult {
	couplings := make([]QUBOCoupling, 0, len(atoms))
	for i := range atoms {
		if atoms[i].Species == SpeciesQPUJobDispatch {
			couplings = append(couplings, DecodeQUBOAtom(&atoms[i]))
		}
	}

	evalEnergy := func(state []uint8) float64 {
		var e float64
		for _, c := range couplings {
			if int(c.VarI) >= numVars || int(c.VarJ) >= numVars {
				continue
			}
			if c.VarI == c.VarJ {
				e += c.Weight * float64(state[c.VarI])
			} else {
				e += c.Weight * float64(state[c.VarI]) * float64(state[c.VarJ])
			}
		}
		return e
	}

	rng := rand.New(rand.NewSource(42))
	curr := make([]uint8, numVars)
	best := make([]uint8, numVars)
	currE := evalEnergy(curr)
	bestE := currE

	for s := 0; s < sweeps; s++ {
		temp := 2.0 * (1.0 - float64(s)/float64(sweeps+1))
		if temp < 0.01 {
			temp = 0.01
		}
		flip := rng.Intn(numVars)
		curr[flip] ^= 1
		nextE := evalEnergy(curr)
		delta := nextE - currE
		if delta <= 0 || rng.Float64() < math.Exp(-delta/temp) {
			currE = nextE
			if currE < bestE {
				bestE = currE
				copy(best, curr)
			}
		} else {
			curr[flip] ^= 1
		}
	}

	seal := SealPostQuantumEnvelope(atoms, domainKey)
	if eng != nil {
		all := append(append([]wal.Atom{}, atoms...), seal)
		_, _ = eng.AppendAtoms(all)
	}

	return QUBOResult{
		NumVariables:  numVars,
		CouplingsRead: len(couplings),
		BestEnergy:    bestE,
		BestSample:    best,
		HyperMode:     StatePlasmaSIMD,
		PQCSealSeqID:  seal.SeqID,
	}
}
