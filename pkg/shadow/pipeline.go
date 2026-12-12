// Package shadow implements Shadow-In / Shadow-Out non-blocking ingestion,
// zero-allocation streaming telemetry analytics, and forward-looking Digital Twin
// capacity forecasting over Epistemic Open Atom.
package shadow

import (
	"math"
	"sync/atomic"
	"time"

	"atom-periodic-engine/pkg/wal"
)

type TelemetrySnapshot struct {
	ShadowIngested     uint64
	ShadowDropped      uint64 // Non-blocking shed count if primary must never stall
	MeanValue          float64
	StdDev             float64
	AnomaliesDetected  uint64
	IngestRatePerSec   float64
	HoursToSegmentFull float64 // Forward-looking predictive horizon
}

// ShadowTap mirrors live production events non-destructively into Epistemic Atom
// while computing streaming Welford variance and forward-looking capacity projections.
type ShadowTap struct {
	eng          *wal.AtomEngine
	ringCh       chan wal.Atom
	ingested     atomic.Uint64
	dropped      atomic.Uint64
	anomalies    atomic.Uint64
	count        uint64
	mean         float64
	m2           float64
	startTime    time.Time
	segmentBytes uint64
}

func NewShadowTap(eng *wal.AtomEngine, bufferDepth int, segmentMaxBytes uint64) *ShadowTap {
	st := &ShadowTap{
		eng:          eng,
		ringCh:       make(chan wal.Atom, bufferDepth),
		startTime:    time.Now(),
		segmentBytes: segmentMaxBytes,
	}
	go st.drainWorker()
	return st
}

// ShadowIn mirrors an event without ever blocking the caller's primary production path.
func (s *ShadowTap) ShadowIn(a wal.Atom) bool {
	select {
	case s.ringCh <- a:
		return true
	default:
		s.dropped.Add(1)
		return false
	}
}

func (s *ShadowTap) drainWorker() {
	batch := make([]wal.Atom, 0, 256)
	for a := range s.ringCh {
		batch = append(batch, a)
		for len(batch) < 256 {
			select {
			case next := <-s.ringCh:
				batch = append(batch, next)
			default:
				goto flush
			}
		}
	flush:
		// Streaming Welford online analytics & 3-sigma anomaly detection
		for i := range batch {
			val := float64(batch[i].SeqID%1000) + float64(batch[i].Species&0xFF)
			s.count++
			delta := val - s.mean
			s.mean += delta / float64(s.count)
			delta2 := val - s.mean
			s.m2 += delta * delta2

			if s.count > 30 {
				variance := s.m2 / float64(s.count-1)
				std := math.Sqrt(variance)
				if std > 0 && math.Abs(val-s.mean) > 3.0*std {
					s.anomalies.Add(1)
				}
			}
		}
		if s.eng != nil {
			_, _ = s.eng.AppendAtoms(batch)
		}
		s.ingested.Add(uint64(len(batch)))
		batch = batch[:0]
	}
}

// ForecastAndVerify computes real-time telemetry and projects forward storage horizon
// (Shadow-Out verification report).
func (s *ShadowTap) ForecastAndVerify() TelemetrySnapshot {
	elapsed := time.Since(s.startTime).Seconds()
	if elapsed <= 0 {
		elapsed = 0.001
	}
	ing := s.ingested.Load()
	rate := float64(ing) / elapsed
	bytesPerSec := rate * 64.0
	hoursLeft := 9999.0
	if bytesPerSec > 0 && s.segmentBytes > 0 {
		hoursLeft = (float64(s.segmentBytes) / bytesPerSec) / 3600.0
	}
	var std float64
	if s.count > 1 {
		std = math.Sqrt(s.m2 / float64(s.count-1))
	}
	return TelemetrySnapshot{
		ShadowIngested:     ing,
		ShadowDropped:      s.dropped.Load(),
		MeanValue:          s.mean,
		StdDev:             std,
		AnomaliesDetected:  s.anomalies.Load(),
		IngestRatePerSec:   rate,
		HoursToSegmentFull: hoursLeft,
	}
}

func (s *ShadowTap) Close() {
	close(s.ringCh)
	for len(s.ringCh) > 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(10 * time.Millisecond)
}
