package blockchain

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tbc/chain/internal/wallet"
)

func testParams() Params {
	p := DefaultParams()
	p.InitialDifficulty = 2
	p.TargetBlockSeconds = 10
	p.AdjustEvery = 5
	p.Subsidy = 50
	return p
}

func coinbaseTx(to string, amount uint64, data string) Transaction {
	return Transaction{From: CoinbaseFrom, To: to, Amount: amount, Data: data}
}

func signedTx(t *testing.T, w *wallet.Wallet, to string, amount, fee, nonce uint64) Transaction {
	t.Helper()
	tx := Transaction{From: w.Address, To: to, Amount: amount, Fee: fee, Nonce: nonce}
	tx.Sign(w)
	return tx
}

func TestCanonicalSerializationIsDeterministic(t *testing.T) {
	tx := Transaction{From: "a", To: "b", Amount: 10, Fee: 1, Nonce: 3, Data: "x", PublicKey: []byte{1, 2, 3}}
	first := tx.Canonical()
	tx2 := tx
	tx2.Signature = []byte{9, 9, 9}
	if !bytes.Equal(first, tx2.Canonical()) {
		t.Fatal("signature must not affect the canonical bytes")
	}
	if tx.ID() != tx2.ID() {
		t.Fatal("transaction id must not depend on the signature")
	}
	tx2.To = "c"
	if bytes.Equal(first, tx2.Canonical()) {
		t.Fatal("changing a field must change the canonical bytes")
	}
}

func TestSignatureVerification(t *testing.T) {
	w := wallet.NewFromSeed("alice")
	tx := signedTx(t, w, wallet.NewFromSeed("bob").Address, 10, 1, 0)
	if err := tx.ValidateSignature(); err != nil {
		t.Fatalf("valid transaction rejected: %v", err)
	}
	tampered := tx
	tampered.Amount = 11
	if err := tampered.ValidateSignature(); err == nil {
		t.Fatal("transaction with modified amount passed verification")
	}
	other := wallet.NewFromSeed("mallory")
	forged := tx
	forged.PublicKey = other.Public
	forged.Signature = other.Sign(tx.SigningHash())
	if err := forged.ValidateSignature(); err == nil {
		t.Fatal("signature of another key passed verification")
	}
}

func TestWalletSeedIsDeterministic(t *testing.T) {
	a := wallet.NewFromSeed("seed")
	b := wallet.NewFromSeed("seed")
	c := wallet.NewFromSeed("other")
	if a.Address != b.Address {
		t.Fatal("same seed must give the same address")
	}
	if a.Address == c.Address {
		t.Fatal("different seeds must give different addresses")
	}
	if !wallet.ValidAddress(a.Address) {
		t.Fatalf("invalid address format %q", a.Address)
	}
}

func TestMerkleRootEvenCount(t *testing.T) {
	txs := []Transaction{
		{From: "a", To: "b", Amount: 1},
		{From: "b", To: "c", Amount: 2},
		{From: "c", To: "d", Amount: 3},
		{From: "d", To: "e", Amount: 4},
	}
	root := MerkleRootHex(txs)
	if len(root) != 64 {
		t.Fatalf("root must be 32 bytes, got %q", root)
	}
	if root != MerkleRootHex(txs) {
		t.Fatal("merkle root is not deterministic")
	}
	changed := append([]Transaction{}, txs...)
	changed[2].Amount = 30
	if root == MerkleRootHex(changed) {
		t.Fatal("merkle root did not change after transaction modification")
	}
}

func TestMerkleRootOddCountDuplicatesLast(t *testing.T) {
	three := []Transaction{
		{From: "a", To: "b", Amount: 1},
		{From: "b", To: "c", Amount: 2},
		{From: "c", To: "d", Amount: 3},
	}
	four := append(append([]Transaction{}, three...), three[2])
	if MerkleRootHex(three) != MerkleRootHex(four) {
		t.Fatal("odd level must duplicate the last hash")
	}
}

func TestMerkleRootSingleAndEmpty(t *testing.T) {
	single := []Transaction{{From: "a", To: "b", Amount: 1}}
	if MerkleRootHex(single) == strings.Repeat("0", 64) {
		t.Fatal("single leaf root must not be zero")
	}
	if MerkleRootHex(nil) == "" {
		t.Fatal("empty tree must still produce a root")
	}
}

func TestMerkleProofForAllIndices(t *testing.T) {
	for n := 1; n <= 7; n++ {
		txs := make([]Transaction, n)
		for i := range txs {
			txs[i] = Transaction{From: "a", To: "b", Amount: uint64(i + 1), Data: strings.Repeat("x", i)}
		}
		root := MerkleRootHex(txs)
		for i := range txs {
			proof, err := BuildProof(txs, i)
			if err != nil {
				t.Fatalf("n=%d i=%d: %v", n, i, err)
			}
			if err := VerifyProof(proof.TxID, root, proof.Steps); err != nil {
				t.Fatalf("n=%d i=%d: proof rejected: %v", n, i, err)
			}
			if i > 0 {
				bad := proof.Steps[0]
				bad.Hash = append([]byte{0xFF}, bad.Hash[1:]...)
				broken := []ProofStep{bad}
				if err := VerifyProof(proof.TxID, root, broken); err == nil {
					t.Fatalf("n=%d i=%d: tampered proof accepted", n, i)
				}
			}
		}
	}
}

func TestProofOutOfRange(t *testing.T) {
	if _, err := BuildProof([]Transaction{{Amount: 1}}, 1); err == nil {
		t.Fatal("expected an error for an out-of-range index")
	}
}

func TestProofOfWork(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	b := NewBlock(1, c.Tip().Hash, 100, 3, wallet.NewFromSeed("miner").Address,
		[]Transaction{coinbaseTx(wallet.NewFromSeed("miner").Address, p.Subsidy, "block-1")})
	tries := b.Mine()
	if tries == 0 {
		t.Fatal("mine must make at least one attempt")
	}
	if !strings.HasPrefix(b.Hash, "000") {
		t.Fatalf("hash %s does not have three leading zeros", b.Hash)
	}
	b.Header.Nonce++
	if b.ValidPoW() {
		t.Log("next nonce also satisfies the target; acceptable")
	}
}

func TestAddBlockAndBalances(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	alice := wallet.NewFromSeed("demo")
	bob := wallet.NewFromSeed("bob")
	miner := wallet.NewFromSeed("miner")

	tx := signedTx(t, alice, bob.Address, 100, 2, 0)
	b := NewBlock(1, c.Tip().Hash, 1, 2, miner.Address,
		[]Transaction{coinbaseTx(miner.Address, p.Subsidy+tx.Fee, "block-1"), tx})
	b.Mine()
	if err := c.AddBlock(b); err != nil {
		t.Fatalf("valid block rejected: %v", err)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("chain is invalid: %v", err)
	}
	aliceBalance, _ := c.Balance(alice.Address)
	bobBalance, _ := c.Balance(bob.Address)
	minerBalance, _ := c.Balance(miner.Address)
	if aliceBalance != p.GenesisSupply-102 {
		t.Fatalf("alice balance %d", aliceBalance)
	}
	if bobBalance != 100 {
		t.Fatalf("bob balance %d", bobBalance)
	}
	if minerBalance != p.Subsidy+2 {
		t.Fatalf("miner balance %d, expected %d", minerBalance, p.Subsidy+2)
	}
	acc, _ := c.Account(alice.Address)
	if acc.Nonce != 1 {
		t.Fatalf("alice nonce %d", acc.Nonce)
	}
}

func TestChainDetectsTamperedAmount(t *testing.T) {
	c, _ := buildTestChain(t, 3)
	c.Blocks[1].Transactions[1].Amount += 1
	if err := c.Validate(); err == nil {
		t.Fatal("tampered amount was not detected")
	}
}

func TestChainDetectsTamperedBlockWithRecomputedHash(t *testing.T) {
	c, _ := buildTestChain(t, 4)
	b := c.Blocks[1]
	b.Header.Timestamp += 1000
	b.Hash = b.ComputeHash()
	b.Mine()
	err := c.Validate()
	if err == nil {
		t.Fatal("recomputed block was not detected")
	}
	if !strings.Contains(err.Error(), "previous hash") {
		t.Fatalf("expected a broken link error, got %v", err)
	}
}

func TestChainDetectsRecomputedTransactionWithSignature(t *testing.T) {
	c, _ := buildTestChain(t, 4)
	b := c.Blocks[1]
	b.Transactions[1].Amount += 1000
	b.Header.MerkleRoot = MerkleRootHex(b.Transactions)
	b.Hash = b.ComputeHash()
	b.Mine()
	err := c.Validate()
	if err == nil {
		t.Fatal("recomputed block was not detected")
	}
	if !strings.Contains(err.Error(), "signature") {
		t.Fatalf("expected a signature error, got %v", err)
	}
}

func TestChainRejectsWrongMinerReward(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	alice := wallet.NewFromSeed("demo")
	miner := wallet.NewFromSeed("miner")
	tx := signedTx(t, alice, wallet.NewFromSeed("bob").Address, 10, 1, 0)
	b := NewBlock(1, c.Tip().Hash, 1, 2, miner.Address,
		[]Transaction{coinbaseTx(miner.Address, p.Subsidy+tx.Fee+1, "block-1"), tx})
	b.Mine()
	if err := c.AddBlock(b); err == nil || !strings.Contains(err.Error(), "miner reward") {
		t.Fatalf("expected a reward error, got %v", err)
	}
}

func TestChainRejectsReplayedTransactionInsideBlock(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	alice := wallet.NewFromSeed("demo")
	miner := wallet.NewFromSeed("miner")
	tx := signedTx(t, alice, wallet.NewFromSeed("bob").Address, 1, 0, 0)
	b := NewBlock(1, c.Tip().Hash, 1, 2, miner.Address,
		[]Transaction{coinbaseTx(miner.Address, p.Subsidy+tx.Fee, "block-1"), tx, tx})
	b.Mine()
	if err := c.AddBlock(b); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected a duplicate error, got %v", err)
	}
}

func TestChainRejectsBadNonceAndBalance(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	alice := wallet.NewFromSeed("demo")
	miner := wallet.NewFromSeed("miner")

	badNonce := signedTx(t, alice, wallet.NewFromSeed("bob").Address, 1, 0, 5)
	b := NewBlock(1, c.Tip().Hash, 1, 2, miner.Address,
		[]Transaction{coinbaseTx(miner.Address, p.Subsidy, "block-1"), badNonce})
	b.Mine()
	if err := c.AddBlock(b); err == nil || !strings.Contains(err.Error(), "nonce") {
		t.Fatalf("expected a nonce error, got %v", err)
	}

	tooMuch := signedTx(t, alice, wallet.NewFromSeed("bob").Address, p.GenesisSupply+1, 0, 0)
	b2 := NewBlock(1, c.Tip().Hash, 1, 2, miner.Address,
		[]Transaction{coinbaseTx(miner.Address, p.Subsidy, "block-2"), tooMuch})
	b2.Mine()
	if err := c.AddBlock(b2); err == nil || !strings.Contains(err.Error(), "insufficient balance") {
		t.Fatalf("expected an insufficient balance error, got %v", err)
	}
}

func TestChainRejectsTimestampGoingBack(t *testing.T) {
	c, _ := buildTestChain(t, 2)
	parent := c.Tip()
	b := NewBlock(parent.Header.Index+1, parent.Hash, parent.Header.Timestamp-10, 2,
		wallet.NewFromSeed("miner").Address, []Transaction{coinbaseTx(wallet.NewFromSeed("miner").Address, 50, "back")})
	b.Mine()
	if err := c.AddBlock(b); err == nil || !strings.Contains(err.Error(), "time") {
		t.Fatalf("expected a timestamp error, got %v", err)
	}
}

func TestDifficultyAdjustment(t *testing.T) {
	p := testParams()
	p.InitialDifficulty = 2
	p.AdjustEvery = 4
	c := NewChain(p)
	miner := wallet.NewFromSeed("miner")
	// Fast blocks should lower the difficulty.
	ts := int64(1)
	for i := 0; i < 4; i++ {
		d, _ := c.ExpectedDifficulty(uint64(i + 1))
		b := NewBlock(uint64(i+1), c.Tip().Hash, ts, d, miner.Address,
			[]Transaction{coinbaseTx(miner.Address, p.Subsidy, "fast")})
		b.Mine()
		if err := c.AddBlock(b); err != nil {
			t.Fatalf("block %d: %v", i+1, err)
		}
		ts++
	}
	next, err := c.ExpectedDifficulty(4)
	if err != nil {
		t.Fatal(err)
	}
	if next >= 2 {
		t.Fatalf("difficulty must decrease for fast blocks, got %d", next)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	c, _ := buildTestChain(t, 3)
	path := t.TempDir() + "/chain.json"
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadChain(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Tip().Hash != c.Tip().Hash {
		t.Fatal("tip hash changed after reload")
	}
	if loaded.TotalWork().Cmp(c.TotalWork()) != 0 {
		t.Fatal("total work changed after reload")
	}
	loaded.Blocks[1].Transactions[1].Amount++
	if err := loaded.Validate(); err == nil {
		t.Fatal("tampered file was accepted")
	}
}

func TestForkChoicePrefersMoreWork(t *testing.T) {
	p := testParams()
	base := NewChain(p)
	alice := wallet.NewFromSeed("demo")
	miner := wallet.NewFromSeed("miner")
	other := wallet.NewFromSeed("other")

	shorter := &Chain{Params: p, Blocks: append([]*Block{}, base.Blocks...)}
	longer := &Chain{Params: p, Blocks: append([]*Block{}, base.Blocks...)}
	ts := int64(1)
	for i := 0; i < 2; i++ {
		b := NewBlock(shorter.Height()+1, shorter.Tip().Hash, ts, 2, miner.Address,
			[]Transaction{coinbaseTx(miner.Address, p.Subsidy, "short")})
		b.Mine()
		if err := shorter.AddBlock(b); err != nil {
			t.Fatal(err)
		}
		ts++
	}
	ts = 100
	for i := 0; i < 4; i++ {
		b := NewBlock(longer.Height()+1, longer.Tip().Hash, ts, 2, other.Address,
			[]Transaction{coinbaseTx(other.Address, p.Subsidy, "long")})
		b.Mine()
		if err := longer.AddBlock(b); err != nil {
			t.Fatal(err)
		}
		ts++
	}
	tx := signedTx(t, alice, wallet.NewFromSeed("bob").Address, 5, 1, 0)
	b := NewBlock(shorter.Height()+1, shorter.Tip().Hash, 500, 2, miner.Address,
		[]Transaction{coinbaseTx(miner.Address, p.Subsidy+1, "with-tx"), tx})
	b.Mine()
	if err := shorter.AddBlock(b); err != nil {
		t.Fatal(err)
	}

	replaced, dropped, err := shorter.ReplaceIfBetter(longer)
	if err != nil {
		t.Fatal(err)
	}
	if !replaced {
		t.Fatal("heavier chain was not adopted")
	}
	if shorter.Tip().Hash != longer.Tip().Hash {
		t.Fatal("tip was not replaced")
	}
	found := false
	for _, tx := range dropped {
		if tx.Amount == 5 {
			found = true
		}
	}
	if !found {
		t.Fatal("transaction from the losing branch was not returned")
	}
	if replacedAgain, _, _ := shorter.ReplaceIfBetter(longer); replacedAgain {
		t.Fatal("equal chain must not replace the current one")
	}
}

func TestMempoolValidation(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	m := NewMempool()
	alice := wallet.NewFromSeed("demo")
	bob := wallet.NewFromSeed("bob").Address

	valid := signedTx(t, alice, bob, 10, 1, 0)
	if err := m.Add(c, &valid); err != nil {
		t.Fatalf("valid tx rejected: %v", err)
	}
	if err := m.Add(c, &valid); err == nil {
		t.Fatal("duplicate tx accepted")
	}
	badSig := signedTx(t, alice, bob, 10, 1, 1)
	badSig.Signature[0] ^= 0xFF
	if err := m.Add(c, &badSig); err == nil {
		t.Fatal("bad signature accepted")
	}
	badNonce := signedTx(t, alice, bob, 10, 1, 7)
	if err := m.Add(c, &badNonce); err == nil {
		t.Fatal("bad nonce accepted")
	}
	tooBig := signedTx(t, alice, bob, p.GenesisSupply, 0, 1)
	if err := m.Add(c, &tooBig); err == nil {
		t.Fatal("tx spending more than the balance accepted")
	}
	next := signedTx(t, alice, bob, 10, 1, 1)
	if err := m.Add(c, &next); err != nil {
		t.Fatalf("second sequential tx rejected: %v", err)
	}
	if m.Len() != 2 {
		t.Fatalf("mempool size %d", m.Len())
	}
	m.Remove([]string{valid.ID()})
	if m.Len() != 1 {
		t.Fatalf("mempool size after removal %d", m.Len())
	}
}

func TestMempoolSelectKeepsNonceOrder(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	m := NewMempool()
	alice := wallet.NewFromSeed("demo")
	bob := wallet.NewFromSeed("bob").Address
	for i := uint64(0); i < 5; i++ {
		tx := signedTx(t, alice, bob, 1, 1, i)
		if err := m.Add(c, &tx); err != nil {
			t.Fatal(err)
		}
	}
	selected := m.Select(10)
	for i := 1; i < len(selected); i++ {
		if selected[i].Nonce < selected[i-1].Nonce {
			t.Fatal("transactions are not sorted by nonce")
		}
	}
	if len(m.Select(2)) != 2 {
		t.Fatal("limit is not applied")
	}
}

func TestGenesisIsDeterministic(t *testing.T) {
	p := testParams()
	a := NewChain(p)
	b := NewChain(p)
	if a.Blocks[0].Hash != b.Blocks[0].Hash {
		t.Fatal("genesis differs between nodes")
	}
	if err := a.Validate(); err != nil {
		t.Fatalf("genesis chain is invalid: %v", err)
	}
}

func TestRejectGenesisWithWrongAllocation(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	c.Blocks[0].Transactions[0].Amount = 1
	if err := c.Validate(); err == nil {
		t.Fatal("tampered genesis accepted")
	}
}

func TestCoibaseTxCannotBeSigned(t *testing.T) {
	tx := coinbaseTx(wallet.NewFromSeed("a").Address, 1, "")
	if err := tx.ValidateSignature(); err == nil {
		t.Fatal("coinbase transaction must not pass user signature validation")
	}
}

func TestJSONRoundTripOfChain(t *testing.T) {
	c, _ := buildTestChain(t, 2)
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Chain
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("decoded chain is invalid: %v", err)
	}
}

func TestExpectedDifficultyLimits(t *testing.T) {
	p := testParams()
	c := NewChain(p)
	if d, err := c.ExpectedDifficulty(0); err != nil || d != p.InitialDifficulty {
		t.Fatalf("genesis difficulty %d, %v", d, err)
	}
	if _, err := c.ExpectedDifficulty(100); err == nil {
		t.Fatal("expected an error for an unknown height")
	}
}

func buildTestChain(t *testing.T, blocks int) (*Chain, *wallet.Wallet) {
	t.Helper()
	p := testParams()
	c := NewChain(p)
	alice := wallet.NewFromSeed("demo")
	bob := wallet.NewFromSeed("bob")
	miner := wallet.NewFromSeed("miner")
	ts := int64(1)
	for i := 0; i < blocks; i++ {
		tx := signedTx(t, alice, bob.Address, 10, 1, uint64(i))
		b := NewBlock(c.Height()+1, c.Tip().Hash, ts, 2, miner.Address,
			[]Transaction{coinbaseTx(miner.Address, p.Subsidy+tx.Fee, "block"), tx})
		b.Mine()
		if err := c.AddBlock(b); err != nil {
			t.Fatalf("block %d: %v", i+1, err)
		}
		ts++
	}
	return c, alice
}
