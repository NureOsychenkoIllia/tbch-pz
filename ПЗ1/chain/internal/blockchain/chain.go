package blockchain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"

	"tbc/chain/internal/wallet"
)

// Account is a balance and the next expected nonce.
type Account struct {
	Balance uint64 `json:"balance"`
	Nonce   uint64 `json:"nonce"`
}

// Chain is a block sequence with network parameters.
type Chain struct {
	Params Params   `json:"params"`
	Blocks []*Block `json:"blocks"`
}

// NewChain creates a chain with a deterministic genesis block.
func NewChain(p Params) *Chain {
	c := &Chain{Params: p}
	coinbase := Transaction{From: CoinbaseFrom, To: p.GenesisAddress, Amount: p.GenesisSupply, Data: "genesis"}
	genesis := NewBlock(0, "", 0, p.InitialDifficulty, "genesis", []Transaction{coinbase})
	genesis.Mine()
	c.Blocks = []*Block{genesis}
	return c
}

// Height is the index of the last block.
func (c *Chain) Height() uint64 { return uint64(len(c.Blocks) - 1) }

// Tip returns the last block.
func (c *Chain) Tip() *Block { return c.Blocks[len(c.Blocks)-1] }

// TotalWork is the sum of 16^d over the chain.
func (c *Chain) TotalWork() *big.Int {
	total := new(big.Int)
	for _, b := range c.Blocks {
		w := new(big.Int).Exp(big.NewInt(16), big.NewInt(int64(b.Header.Difficulty)), nil)
		total.Add(total, w)
	}
	return total
}

// ExpectedDifficulty applies the retarget rule for the given height.
func (c *Chain) ExpectedDifficulty(height uint64) (uint32, error) {
	if height == 0 {
		return c.Params.InitialDifficulty, nil
	}
	if height > uint64(len(c.Blocks)) {
		return 0, fmt.Errorf("height %d is beyond the chain", height)
	}
	parent := c.Blocks[height-1].Header
	k := c.Params.AdjustEvery
	if k == 0 || height%k != 0 || height < k {
		return parent.Difficulty, nil
	}
	start := c.Blocks[height-k].Header
	actual := parent.Timestamp - start.Timestamp
	expected := int64(k) * c.Params.TargetBlockSeconds
	if expected <= 0 {
		return parent.Difficulty, nil
	}
	newDiff := int64(parent.Difficulty)
	if actual <= 0 {
		newDiff = newDiff / 4
	} else {
		newDiff = (newDiff*actual + expected/2) / expected
	}
	// Clamp each retarget to a factor of four.
	minDiff := int64(parent.Difficulty) / 4
	maxDiff := int64(parent.Difficulty) * 4
	if newDiff < minDiff {
		newDiff = minDiff
	}
	if newDiff > maxDiff {
		newDiff = maxDiff
	}
	if newDiff < 1 {
		newDiff = 1
	}
	if newDiff > 8 {
		newDiff = 8
	}
	return uint32(newDiff), nil
}

// State replays the chain and returns balances and nonces.
func (c *Chain) State() (map[string]*Account, error) {
	state := make(map[string]*Account)
	if err := c.apply(state); err != nil {
		return nil, err
	}
	return state, nil
}

// Account returns the state of one address.
func (c *Chain) Account(addr string) (Account, error) {
	state, err := c.State()
	if err != nil {
		return Account{}, err
	}
	if a, ok := state[addr]; ok {
		return *a, nil
	}
	return Account{}, nil
}

// Balance returns the balance of an address.
func (c *Chain) Balance(addr string) (uint64, error) {
	a, err := c.Account(addr)
	return a.Balance, err
}

// HasTx reports whether the transaction is already on chain.
func (c *Chain) HasTx(id string) bool {
	for _, b := range c.Blocks {
		for i := range b.Transactions {
			if b.Transactions[i].ID() == id {
				return true
			}
		}
	}
	return false
}

func addFunds(acc *Account, amount uint64) error {
	if acc.Balance > math.MaxUint64-amount {
		return errors.New("balance overflow")
	}
	acc.Balance += amount
	return nil
}

// apply validates and executes the whole chain.
func (c *Chain) apply(state map[string]*Account) error {
	seen := make(map[string]bool)
	for i, b := range c.Blocks {
		if err := c.validateBlock(i, b, state, seen); err != nil {
			return fmt.Errorf("block %d: %w", i, err)
		}
		if err := applyBlock(state, b); err != nil {
			return fmt.Errorf("block %d: %w", i, err)
		}
	}
	return nil
}

// Validate checks hashes, links, PoW, difficulty, Merkle roots,
// signatures, nonces, balances and miner rewards.
func (c *Chain) Validate() error {
	if len(c.Blocks) == 0 {
		return errors.New("chain is empty")
	}
	state := make(map[string]*Account)
	return c.apply(state)
}

func (c *Chain) validateBlock(i int, b *Block, state map[string]*Account, seen map[string]bool) error {
	h := &b.Header
	if h.Index != uint64(i) {
		return fmt.Errorf("unexpected index %d", h.Index)
	}
	if b.Hash != b.ComputeHash() {
		return errors.New("stored block hash does not match the header")
	}
	if !b.ValidPoW() {
		return fmt.Errorf("proof of work does not meet difficulty %d", h.Difficulty)
	}
	if h.MerkleRoot != MerkleRootHex(b.Transactions) {
		return errors.New("merkle root does not match transactions")
	}
	if len(b.Transactions) == 0 {
		return errors.New("block has no transactions")
	}
	first := &b.Transactions[0]
	if !first.IsCoinbase() {
		return errors.New("first transaction must be the miner reward")
	}
	if i == 0 {
		if h.PrevHash != "" || h.Timestamp != 0 || h.Difficulty != c.Params.InitialDifficulty {
			return errors.New("invalid genesis header")
		}
		if len(b.Transactions) != 1 || first.To != c.Params.GenesisAddress || first.Amount != c.Params.GenesisSupply {
			return errors.New("invalid genesis allocation")
		}
		return nil
	}
	prev := c.Blocks[i-1]
	if h.PrevHash != prev.ComputeHash() {
		return errors.New("previous hash does not match the parent block")
	}
	if h.Timestamp < prev.Header.Timestamp {
		return errors.New("timestamp goes back in time")
	}
	expected, err := c.ExpectedDifficulty(uint64(i))
	if err != nil {
		return err
	}
	if h.Difficulty != expected {
		return fmt.Errorf("difficulty %d, expected %d", h.Difficulty, expected)
	}
	if !wallet.ValidAddress(h.Miner) {
		return errors.New("invalid miner address")
	}
	fees := uint64(0)
	for j := 1; j < len(b.Transactions); j++ {
		tx := &b.Transactions[j]
		if tx.IsCoinbase() {
			return errors.New("only one coinbase transaction is allowed")
		}
		if tx.Amount == 0 {
			return errors.New("transfer amount must be positive")
		}
		if tx.Fee > math.MaxUint64-fees {
			return errors.New("fee overflow")
		}
		fees += tx.Fee
	}
	reward := c.Params.Subsidy + fees
	if reward < c.Params.Subsidy {
		return errors.New("reward overflow")
	}
	if first.To != h.Miner {
		return errors.New("miner reward is paid to another address")
	}
	if first.Amount != reward {
		return fmt.Errorf("miner reward %d, expected %d (subsidy %d + fees %d)", first.Amount, reward, c.Params.Subsidy, fees)
	}
	for j := 1; j < len(b.Transactions); j++ {
		tx := &b.Transactions[j]
		id := tx.ID()
		if seen[id] {
			return fmt.Errorf("duplicate transaction %s", id)
		}
		seen[id] = true
		if err := tx.ValidateSignature(); err != nil {
			return fmt.Errorf("transaction %s: %w", id, err)
		}
		acc := state[tx.From]
		if acc == nil {
			acc = &Account{}
			state[tx.From] = acc
		}
		if tx.Nonce != acc.Nonce {
			return fmt.Errorf("transaction %s: nonce %d, expected %d", id, tx.Nonce, acc.Nonce)
		}
		cost := tx.Amount + tx.Fee
		if cost < tx.Amount {
			return errors.New("amount + fee overflow")
		}
		if acc.Balance < cost {
			return fmt.Errorf("transaction %s: insufficient balance %d, need %d", id, acc.Balance, cost)
		}
	}
	return nil
}

// applyBlock applies block transactions to the state.
func applyBlock(state map[string]*Account, b *Block) error {
	for j := range b.Transactions {
		tx := &b.Transactions[j]
		if tx.IsCoinbase() {
			acc := state[tx.To]
			if acc == nil {
				acc = &Account{}
				state[tx.To] = acc
			}
			if err := addFunds(acc, tx.Amount); err != nil {
				return err
			}
			continue
		}
		from := state[tx.From]
		if from == nil {
			from = &Account{}
			state[tx.From] = from
		}
		from.Balance -= tx.Amount + tx.Fee
		from.Nonce++
		to := state[tx.To]
		if to == nil {
			to = &Account{}
			state[tx.To] = to
		}
		if err := addFunds(to, tx.Amount); err != nil {
			return err
		}
	}
	return nil
}

// AddBlock validates and appends a block.
func (c *Chain) AddBlock(b *Block) error {
	candidate := &Chain{Params: c.Params, Blocks: append(append([]*Block{}, c.Blocks...), b)}
	if err := candidate.Validate(); err != nil {
		return err
	}
	c.Blocks = candidate.Blocks
	return nil
}

// ReplaceIfBetter switches to a heavier valid chain and returns
// transactions from orphaned blocks.
func (c *Chain) ReplaceIfBetter(other *Chain) (bool, []Transaction, error) {
	if err := other.Validate(); err != nil {
		return false, nil, err
	}
	if other.TotalWork().Cmp(c.TotalWork()) <= 0 {
		return false, nil, nil
	}
	kept := make(map[string]bool)
	for _, b := range other.Blocks {
		for i := range b.Transactions {
			kept[b.Transactions[i].ID()] = true
		}
	}
	var dropped []Transaction
	for _, b := range c.Blocks {
		for i := range b.Transactions {
			tx := b.Transactions[i]
			if tx.IsCoinbase() || kept[tx.ID()] {
				continue
			}
			dropped = append(dropped, tx)
		}
	}
	c.Blocks = append([]*Block{}, other.Blocks...)
	return true, dropped, nil
}

// Save writes the chain atomically.
func (c *Chain) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadChain reads and validates a chain file.
func LoadChain(path string) (*Chain, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Chain
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("loaded chain is invalid: %w", err)
	}
	return &c, nil
}
