package blockchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// hashPair builds an inner node; 0x00/0x01 prefixes separate leaves from nodes.
func hashPair(left, right []byte) []byte {
	h := sha256.New()
	h.Write([]byte{0x01})
	h.Write(left)
	h.Write(right)
	return h.Sum(nil)
}

func hashLeaf(data []byte) []byte {
	h := sha256.New()
	h.Write([]byte{0x00})
	h.Write(data)
	return h.Sum(nil)
}

// MerkleRoot computes the Merkle root of the transactions.
// Odd levels duplicate the last hash.
func MerkleRoot(txs []Transaction) []byte {
	if len(txs) == 0 {
		return sha256.New().Sum(nil)
	}
	level := make([][]byte, len(txs))
	for i := range txs {
		id := txs[i].ID()
		raw, _ := hex.DecodeString(id)
		level[i] = hashLeaf(raw)
	}
	for len(level) > 1 {
		if len(level)%2 == 1 {
			level = append(level, level[len(level)-1])
		}
		next := make([][]byte, 0, len(level)/2)
		for i := 0; i < len(level); i += 2 {
			next = append(next, hashPair(level[i], level[i+1]))
		}
		level = next
	}
	return level[0]
}

// MerkleRootHex returns the root as hex.
func MerkleRootHex(txs []Transaction) string {
	return hex.EncodeToString(MerkleRoot(txs))
}

// ProofStep is one sibling on the path to the root.
type ProofStep struct {
	Hash   []byte `json:"hash"`
	IsLeft bool   `json:"is_left"` // sibling is on the left
}

// MerkleProof proves transaction inclusion.
type MerkleProof struct {
	TxID  string      `json:"tx_id"`
	Index int         `json:"index"`
	Root  string      `json:"root"`
	Steps []ProofStep `json:"steps"`
}

// BuildProof builds the path for the transaction at index.
func BuildProof(txs []Transaction, index int) (*MerkleProof, error) {
	if index < 0 || index >= len(txs) {
		return nil, fmt.Errorf("transaction index %d out of range", index)
	}
	level := make([][]byte, len(txs))
	for i := range txs {
		raw, _ := hex.DecodeString(txs[i].ID())
		level[i] = hashLeaf(raw)
	}
	proof := &MerkleProof{TxID: txs[index].ID(), Index: index, Root: hex.EncodeToString(MerkleRoot(txs))}
	pos := index
	for len(level) > 1 {
		if len(level)%2 == 1 {
			level = append(level, level[len(level)-1])
		}
		var sibling []byte
		isLeft := pos%2 == 1
		if isLeft {
			sibling = level[pos-1]
		} else {
			sibling = level[pos+1]
		}
		proof.Steps = append(proof.Steps, ProofStep{Hash: sibling, IsLeft: isLeft})
		next := make([][]byte, 0, len(level)/2)
		for i := 0; i < len(level); i += 2 {
			next = append(next, hashPair(level[i], level[i+1]))
		}
		level = next
		pos /= 2
	}
	return proof, nil
}

// VerifyProof checks inclusion against the root.
func VerifyProof(txID string, root string, proof []ProofStep) error {
	raw, err := hex.DecodeString(txID)
	if err != nil {
		return errors.New("invalid transaction id")
	}
	cur := hashLeaf(raw)
	for i, step := range proof {
		if len(step.Hash) != sha256.Size {
			return fmt.Errorf("step %d: sibling hash must be 32 bytes", i)
		}
		if step.IsLeft {
			cur = hashPair(step.Hash, cur)
		} else {
			cur = hashPair(cur, step.Hash)
		}
	}
	expected, err := hex.DecodeString(root)
	if err != nil {
		return errors.New("invalid merkle root")
	}
	if !bytes.Equal(cur, expected) {
		return errors.New("merkle proof does not match the root")
	}
	return nil
}
