package crypto_test

import (
	"bytes"
	"testing"

	"atom-periodic-engine/pkg/crypto"
)

func TestMLKEM768TamperAndRoundtrip(t *testing.T) {
	dk, ek, err := crypto.GenerateMLKEM768Keypair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	msg := []byte("VANCOUVER-SOVEREIGN-LEDGER-BLOCK-001")
	frame, err := crypto.SealWithMLKEM768(ek, msg)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	got, err := crypto.OpenWithMLKEM768(dk, frame)
	if err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("roundtrip mismatch: got=%q err=%v", got, err)
	}

	// Adversarial bit-flip on ciphertext must fail authentication
	tampered := frame
	tampered.SealedPayload = append([]byte(nil), frame.SealedPayload...)
	tampered.SealedPayload[0] ^= 0xFF
	if _, err := crypto.OpenWithMLKEM768(dk, tampered); err == nil {
		t.Fatalf("expected GCM auth failure on tampered PQC ciphertext")
	}
}
