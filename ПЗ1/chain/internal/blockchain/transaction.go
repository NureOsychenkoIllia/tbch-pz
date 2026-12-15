package blockchain

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"tbc/chain/internal/wallet"
)

// CoinbaseFrom marks the miner reward transaction.
const CoinbaseFrom = "coinbase"

// Transaction is a signed transfer.
type Transaction struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Amount    uint64 `json:"amount"`
	Fee       uint64 `json:"fee"`
	Nonce     uint64 `json:"nonce"`
	Data      string `json:"data,omitempty"`
	PublicKey []byte `json:"public_key"`
	Signature []byte `json:"signature"`
}

// IsCoinbase reports whether this is the reward transaction.
func (t *Transaction) IsCoinbase() bool { return t.From == CoinbaseFrom }

// Deterministic encoding: identical data always yields identical bytes.
func writeUvarint(buf *bytes.Buffer, v uint64) {
	var tmp [10]byte
	n := putUvarint(tmp[:], v)
	buf.Write(tmp[:n])
}

func writeString(buf *bytes.Buffer, s string) {
	writeUvarint(buf, uint64(len(s)))
	buf.WriteString(s)
}

func writeBytes(buf *bytes.Buffer, b []byte) {
	writeUvarint(buf, uint64(len(b)))
	buf.Write(b)
}

// putUvarint is a local copy of binary.PutUvarint.
func putUvarint(buf []byte, x uint64) int {
	i := 0
	for x >= 0x80 {
		buf[i] = byte(x) | 0x80
		x >>= 7
		i++
	}
	buf[i] = byte(x)
	return i + 1
}

// Canonical returns the signed bytes; the signature is excluded.
func (t *Transaction) Canonical() []byte {
	var buf bytes.Buffer
	buf.WriteByte(1) // format version
	writeString(&buf, t.From)
	writeString(&buf, t.To)
	writeUvarint(&buf, t.Amount)
	writeUvarint(&buf, t.Fee)
	writeUvarint(&buf, t.Nonce)
	writeString(&buf, t.Data)
	writeBytes(&buf, t.PublicKey)
	return buf.Bytes()
}

// SigningHash is the digest that gets signed.
func (t *Transaction) SigningHash() []byte {
	sum := sha256.Sum256(t.Canonical())
	return sum[:]
}

// ID is SHA-256 of the canonical encoding.
func (t *Transaction) ID() string {
	sum := sha256.Sum256(t.Canonical())
	return hex.EncodeToString(sum[:])
}

// Hash returns the transaction ID.
func (t *Transaction) Hash() string { return t.ID() }

// Sign signs the transaction with the sender wallet.
func (t *Transaction) Sign(w *wallet.Wallet) {
	t.From = w.Address
	t.PublicKey = append([]byte(nil), w.Public...)
	t.Signature = w.Sign(t.SigningHash())
}

// ValidateSignature checks that the signature matches the sender.
func (t *Transaction) ValidateSignature() error {
	if t.IsCoinbase() {
		return errors.New("coinbase transaction cannot be signed by a user")
	}
	if !wallet.ValidAddress(t.From) {
		return fmt.Errorf("invalid sender address %q", t.From)
	}
	if len(t.PublicKey) != ed25519.PublicKeySize {
		return errors.New("public key must be 32 bytes")
	}
	if got := wallet.AddressFromPublic(ed25519.PublicKey(t.PublicKey)); got != t.From {
		return fmt.Errorf("public key does not match sender address (derived %s)", got)
	}
	if !wallet.Verify(ed25519.PublicKey(t.PublicKey), t.SigningHash(), t.Signature) {
		return errors.New("ed25519 signature verification failed")
	}
	return nil
}
