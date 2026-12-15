package blockchain

import (
	"fmt"
	"sort"
	"sync"
)

// RejectError explains why a transaction was rejected.
type RejectError struct {
	Code string `json:"code"`
	Msg  string `json:"message"`
}

func (e *RejectError) Error() string { return e.Code + ": " + e.Msg }

func reject(code, format string, args ...any) error {
	return &RejectError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// Mempool holds unconfirmed transactions.
type Mempool struct {
	mu    sync.RWMutex
	txs   map[string]*Transaction
	order []string
}

// NewMempool returns an empty pool.
func NewMempool() *Mempool {
	return &Mempool{txs: make(map[string]*Transaction)}
}

// Len returns the number of pooled transactions.
func (m *Mempool) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.order)
}

// Add validates and enqueues a transaction.
// Checks: signature, balance with pending, nonce, duplicates.
func (m *Mempool) Add(chain *Chain, tx *Transaction) error {
	if tx.IsCoinbase() {
		return reject("invalid_tx", "coinbase transactions cannot be submitted by users")
	}
	if tx.Amount == 0 {
		return reject("invalid_tx", "amount must be positive")
	}
	if err := tx.ValidateSignature(); err != nil {
		return reject("bad_signature", "%v", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	id := tx.ID()
	if _, ok := m.txs[id]; ok {
		return reject("duplicate", "transaction %s is already in the mempool", short(id))
	}
	if chain.HasTx(id) {
		return reject("duplicate", "transaction %s is already confirmed", short(id))
	}
	state, err := chain.State()
	if err != nil {
		return err
	}
	acc := state[tx.From]
	if acc == nil {
		acc = &Account{}
	}
	pending, pendingCost := uint64(0), uint64(0)
	for _, other := range m.txs {
		if other.From != tx.From {
			continue
		}
		pending++
		pendingCost += other.Amount + other.Fee
	}
	expected := acc.Nonce + pending
	if tx.Nonce != expected {
		return reject("bad_nonce", "nonce %d, expected %d (account %d + %d pending)", tx.Nonce, expected, acc.Nonce, pending)
	}
	if acc.Balance < pendingCost {
		return reject("insufficient_funds", "pending transactions already exceed the balance")
	}
	available := acc.Balance - pendingCost
	cost := tx.Amount + tx.Fee
	if cost < tx.Amount {
		return reject("invalid_tx", "amount + fee overflow")
	}
	if available < cost {
		return reject("insufficient_funds", "balance %d, available %d, need %d", acc.Balance, available, cost)
	}
	m.txs[id] = tx
	m.order = append(m.order, id)
	return nil
}

// All returns a copy in insertion order.
func (m *Mempool) All() []Transaction {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Transaction, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, *m.txs[id])
	}
	return out
}

// Select picks transactions; per-sender nonces stay ordered.
func (m *Mempool) Select(max int) []Transaction {
	txs := m.All()
	sort.SliceStable(txs, func(i, j int) bool {
		if txs[i].Nonce != txs[j].Nonce {
			return txs[i].Nonce < txs[j].Nonce
		}
		if txs[i].Fee != txs[j].Fee {
			return txs[i].Fee > txs[j].Fee
		}
		return txs[i].From < txs[j].From
	})
	if max > 0 && len(txs) > max {
		txs = txs[:max]
	}
	return txs
}

// Remove drops confirmed transactions.
func (m *Mempool) Remove(ids []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
		delete(m.txs, id)
	}
	kept := m.order[:0]
	for _, id := range m.order {
		if !drop[id] {
			kept = append(kept, id)
		}
	}
	m.order = kept
}

// PurgeConfirmed drops transactions already in the chain.
func (m *Mempool) PurgeConfirmed(chain *Chain) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.order[:0]
	for _, id := range m.order {
		if chain.HasTx(id) {
			delete(m.txs, id)
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
}

// Readd returns orphaned transactions if still valid.
func (m *Mempool) Readd(chain *Chain, txs []Transaction) int {
	added := 0
	for i := range txs {
		tx := txs[i]
		if err := m.Add(chain, &tx); err == nil {
			added++
		}
	}
	return added
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12] + "…"
	}
	return s
}
