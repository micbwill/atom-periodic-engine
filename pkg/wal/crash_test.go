package wal_test

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"atom-periodic-engine/pkg/wal"
)

func TestCrashSubprocessHelper(t *testing.T) {
	crashDir := os.Getenv("ATOM_CRASH_DIR")
	if crashDir == "" {
		t.Skip("helper subprocess only")
	}

	_ = wal.PinWorker(0, 0)
	hot := filepath.Join(crashDir, "hot.wal")
	cold := filepath.Join(crashDir, "cold")

	eng, err := wal.OpenAtomEngine(hot, cold, 4096, 8192, -1)
	if err != nil {
		os.Exit(2)
	}

	batch := make([]wal.Atom, 512)
	for b := 0; b < 4; b++ {
		for i := range batch {
			batch[i].Magic = 0x41544F4D
			batch[i].Species = 0x0099
			batch[i].ValenceMask = wal.ValenceDurable
			binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(b*512+i+1))
		}
		_, _ = eng.AppendAtoms(batch)
	}

	// Drain all 2,048 Atoms to NVMe segment, then abruptly terminate with SIGKILL (kill -9)
	for {
		n, _ := eng.DrainAtoms(1)
		if n <= 0 {
			break
		}
	}
	time.Sleep(10 * time.Millisecond)
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
}

func TestSigkillAndTornSectorRecovery(t *testing.T) {
	dir := t.TempDir()

	// 1. Spawn child process and kill it abruptly via SIGKILL (no Close() cleanup!)
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashSubprocessHelper$")
	cmd.Env = append(os.Environ(), "ATOM_CRASH_DIR="+dir)
	err := cmd.Run()
	if err == nil {
		t.Fatal("expected child process to die from SIGKILL")
	}

	segs, _ := filepath.Glob(filepath.Join(dir, "cold", "atoms_*.wal"))
	if len(segs) == 0 {
		t.Fatal("no segment persisted before SIGKILL")
	}
	segPath := segs[0]

	// 2. Inject simulated power-loss torn write inside Atom #1500 (index 1499 * 64 bytes)
	f, err := os.OpenFile(segPath, os.O_RDWR, 0644)
	if err != nil {
		t.Fatalf("open segment: %v", err)
	}
	tornOffset := int64(1499*64 + 44) // Corrupt payload mid-Atom
	_, _ = f.WriteAt([]byte{0xFF, 0x00, 0xDE, 0xAD}, tornOffset)
	_ = f.Close()

	// 3. Run crash recovery: must recover exact 1,499 valid Atoms and truncate torn tail
	recovered, err := wal.RecoverSegment(segPath)
	if err != nil {
		t.Fatalf("RecoverSegment failed: %v", err)
	}
	if recovered != 1499 {
		t.Fatalf("expected 1499 recovered Atoms before torn sector, got %d", recovered)
	}

	// 4. Verify truncated segment passes full cryptographic chain audit
	_, verifiedCount, err := wal.VerifyAtomSegment(segPath, 0x12345678)
	if err != nil || verifiedCount != 1499 {
		t.Fatalf("post-recovery verification failed: count=%d err=%v", verifiedCount, err)
	}
}
