package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
)

// PQCEncryptedFrame encapsulates a post-quantum ML-KEM-768 key exchange + AES-256-GCM payload.
type PQCEncryptedFrame struct {
	Algorithm     string `json:"algorithm"`
	KEMCiphertext []byte `json:"kem_ciphertext"`
	Nonce         []byte `json:"nonce"`
	SealedPayload []byte `json:"sealed_payload"`
}

// GenerateMLKEM768Keypair creates a NIST FIPS 203 ML-KEM-768 decapsulation/encapsulation keypair.
func GenerateMLKEM768Keypair() (*mlkem.DecapsulationKey768, []byte, error) {
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, nil, err
	}
	return dk, dk.EncapsulationKey().Bytes(), nil
}

// SealWithMLKEM768 encrypts sovereign or inter-node WAL data against future quantum decryption.
func SealWithMLKEM768(encapKeyBytes, plaintext []byte) (PQCEncryptedFrame, error) {
	ek, err := mlkem.NewEncapsulationKey768(encapKeyBytes)
	if err != nil {
		return PQCEncryptedFrame{}, fmt.Errorf("mlkem768: invalid encapsulation key: %w", err)
	}
	sharedSecret, kemCT := ek.Encapsulate()
	aesKey := sha256.Sum256(sharedSecret)

	block, err := aes.NewCipher(aesKey[:])
	if err != nil {
		return PQCEncryptedFrame{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return PQCEncryptedFrame{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return PQCEncryptedFrame{}, err
	}
	sealed := gcm.Seal(nil, nonce, plaintext, kemCT)
	return PQCEncryptedFrame{
		Algorithm:     "NIST-FIPS-203-ML-KEM-768+AES-256-GCM",
		KEMCiphertext: kemCT,
		Nonce:         nonce,
		SealedPayload: sealed,
	}, nil
}

// OpenWithMLKEM768 decapsulates the ML-KEM-768 shared secret and authenticates/decrypts the payload.
func OpenWithMLKEM768(dk *mlkem.DecapsulationKey768, frame PQCEncryptedFrame) ([]byte, error) {
	sharedSecret, err := dk.Decapsulate(frame.KEMCiphertext)
	if err != nil {
		return nil, fmt.Errorf("mlkem768: decapsulate failed: %w", err)
	}
	aesKey := sha256.Sum256(sharedSecret)
	block, err := aes.NewCipher(aesKey[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(frame.Nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("mlkem768: invalid nonce length %d", len(frame.Nonce))
	}
	return gcm.Open(nil, frame.Nonce, frame.SealedPayload, frame.KEMCiphertext)
}
