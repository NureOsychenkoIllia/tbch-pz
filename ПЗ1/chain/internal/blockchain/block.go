package blockchain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"tbc/chain/internal/wallet"
)

// Params are the network parameters shared by all nodes.
type Params struct {
	InitialDifficulty  uint32 `json:"initial_difficulty"`
	TargetBlockSeconds int64  `json:"target_block_seconds"`
	AdjustEvery        uint64 `json:"adjust_every"`
	Subsidy            uint64 `json:"subsidy"`
	MaxTxPerBlock      int    `json:"max_tx_per_block"`
	GenesisAddress     string `json:"genesis_address"`
	GenesisSupply      uint64 `json:"genesis_supply"`
}

// DefaultParams sets difficulty 3, 10 s blocks and a 10-block retarget.
func DefaultParams() Params {
	return Params{
		InitialDifficulty:  3,
		TargetBlockSeconds: 10,
		AdjustEvery:        10,
		Subsidy:            50,
		MaxTxPerBlock:      500,
		GenesisAddress:     wallet.NewFromSeed("demo").Address,
		GenesisSupply:      1_000_000,
	}
}

// Header is hashed to produce the block hash.
type Header struct {
	Index      uint64 `json:"index"`
	Timestamp  int64  `json:"timestamp"`
	PrevHash   string `json:"prev_hash"`
	MerkleRoot string `json:"merkle_root"`
	Difficulty uint32 `json:"difficulty"`
	Nonce      uint64 `json:"nonce"`
	Miner      string `json:"miner"`
}

// Canonical returns the deterministic header encoding.
func (h *Header) Canonical() []byte {
	var buf []byte
	buf = append(buf, 1) // version
	buf = appendUvarint(buf, h.Index)
	buf = appendUvarint(buf, uint64(h.Timestamp))
	buf = appendString(buf, h.PrevHash)
	buf = appendString(buf, h.MerkleRoot)
	buf = appendUvarint(buf, uint64(h.Difficulty))
	buf = appendUvarint(buf, h.Nonce)
	buf = appendString(buf, h.Miner)
	return buf
}

func appendUvarint(buf []byte, v uint64) []byte {
	var tmp [10]byte
	n := putUvarint(tmp[:], v)
	return append(buf, tmp[:n]...)
}

func appendString(buf []byte, s string) []byte {
	buf = appendUvarint(buf, uint64(len(s)))
	return append(buf, s...)
}

// Hash is SHA-256 over the canonical header.
func (h *Header) Hash() string {
	sum := sha256.Sum256(h.Canonical())
	return hex.EncodeToString(sum[:])
}

// Block is a header plus its transactions.
type Block struct {
	Header       Header        `json:"header"`
	Transactions []Transaction `json:"transactions"`
	Hash         string        `json:"hash"`
}

// ComputeHash recomputes the header hash.
func (b *Block) ComputeHash() string { return b.Header.Hash() }

// ValidPoW checks the leading zero nibbles.
func (b *Block) ValidPoW() bool {
	prefix := strings.Repeat("0", int(b.Header.Difficulty))
	return strings.HasPrefix(b.ComputeHash(), prefix)
}

// Mine searches for a satisfying nonce and returns the attempt count.
func (b *Block) Mine() uint64 {
	b.Header.Nonce = 0
	attempts := uint64(0)
	for {
		attempts++
		if b.ValidPoW() {
			b.Hash = b.ComputeHash()
			return attempts
		}
		b.Header.Nonce++
	}
}

// Work is this block's contribution to total work (16^d).
func (b *Block) Work() uint64 {
	w := uint64(1)
	for i := uint32(0); i < b.Header.Difficulty; i++ {
		w *= 16
	}
	return w
}

// NewBlock builds a block with a computed Merkle root.
func NewBlock(index uint64, prevHash string, timestamp int64, difficulty uint32, miner string, txs []Transaction) *Block {
	b := &Block{
		Header: Header{
			Index:      index,
			Timestamp:  timestamp,
			PrevHash:   prevHash,
			MerkleRoot: MerkleRootHex(txs),
			Difficulty: difficulty,
			Miner:      miner,
		},
		Transactions: txs,
	}
	b.Hash = b.ComputeHash()
	return b
}

// String is a short console representation.
func (b *Block) String() string {
	return fmt.Sprintf("#%d %s… txs=%d d=%d nonce=%d", b.Header.Index, b.Hash[:12], len(b.Transactions), b.Header.Difficulty, b.Header.Nonce)
}
