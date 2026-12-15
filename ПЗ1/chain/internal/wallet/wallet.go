// Package wallet implements Ed25519 keys and addresses.
package wallet

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// Wallet is a key pair with an address derived from the public key.
type Wallet struct {
	Private ed25519.PrivateKey
	Public  ed25519.PublicKey
	Address string
}

// New generates a random key pair.
func New() (*Wallet, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Wallet{Private: priv, Public: pub, Address: AddressFromPublic(pub)}, nil
}

// NewFromSeed derives keys deterministically from a label.
func NewFromSeed(seed string) *Wallet {
	sum := sha256.Sum256([]byte("tbc-wallet:" + seed))
	priv := ed25519.NewKeyFromSeed(sum[:])
	return &Wallet{Private: priv, Public: priv.Public().(ed25519.PublicKey), Address: AddressFromPublic(priv.Public().(ed25519.PublicKey))}
}

// FromPrivateHex restores a wallet from a hex private key.
func FromPrivateHex(s string) (*Wallet, error) {
	raw, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid private key hex: %w", err)
	}
	if len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("private key must be %d bytes, got %d", ed25519.PrivateKeySize, len(raw))
	}
	priv := ed25519.PrivateKey(raw)
	pub := priv.Public().(ed25519.PublicKey)
	return &Wallet{Private: priv, Public: pub, Address: AddressFromPublic(pub)}, nil
}

// PrivateHex returns the private key as hex.
func (w *Wallet) PrivateHex() string { return hex.EncodeToString(w.Private) }

// Sign signs a message.
func (w *Wallet) Sign(msg []byte) []byte { return ed25519.Sign(w.Private, msg) }

// Verify checks an Ed25519 signature.
func Verify(pub ed25519.PublicKey, msg, sig []byte) bool {
	if len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, msg, sig)
}

// AddressFromPublic returns the first 20 bytes of SHA-256(pub).
func AddressFromPublic(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:20])
}

// ValidAddress checks the address format.
func ValidAddress(addr string) bool {
	if len(addr) != 40 {
		return false
	}
	_, err := hex.DecodeString(addr)
	return err == nil
}

// AddressFromHex validates and normalizes an address.
func AddressFromHex(s string) (string, error) {
	if !ValidAddress(s) {
		return "", errors.New("address must be 40 hex characters")
	}
	return s, nil
}
