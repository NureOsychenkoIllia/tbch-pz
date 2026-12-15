package node

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tbc/chain/internal/blockchain"
	"tbc/chain/internal/wallet"
)

func testParams() blockchain.Params {
	p := blockchain.DefaultParams()
	p.InitialDifficulty = 2
	p.AdjustEvery = 5
	return p
}

func newNode(t *testing.T, dir, seed string, peers ...string) *Node {
	t.Helper()
	n, err := New(Config{ID: seed, DataDir: dir, Seed: seed, Params: testParams(), Peers: peers})
	if err != nil {
		t.Fatalf("new node: %v", err)
	}
	return n
}

func TestNodeSubmitTransactionAndMine(t *testing.T) {
	n := newNode(t, t.TempDir(), "node-a")
	alice := wallet.NewFromSeed("demo")
	bob := wallet.NewFromSeed("bob")
	acc, err := n.chain.Account(alice.Address)
	if err != nil {
		t.Fatal(err)
	}
	tx := blockchain.Transaction{From: alice.Address, To: bob.Address, Amount: 25, Fee: 1, Nonce: acc.Nonce}
	tx.Sign(alice)
	if err := n.SubmitTx(&tx); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if n.mempool.Len() != 1 {
		t.Fatalf("mempool size %d", n.mempool.Len())
	}
	block, err := n.Mine()
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if len(block.Transactions) != 2 {
		t.Fatalf("block must contain the reward and one transfer, got %d", len(block.Transactions))
	}
	if n.mempool.Len() != 0 {
		t.Fatal("mined transaction was not removed from the mempool")
	}
	if err := n.chain.Validate(); err != nil {
		t.Fatalf("chain is invalid: %v", err)
	}
	balance, _ := n.chain.Balance(bob.Address)
	if balance != 25 {
		t.Fatalf("bob balance %d", balance)
	}
}

func TestNodeRejectsForgedTransaction(t *testing.T) {
	n := newNode(t, t.TempDir(), "node-a")
	alice := wallet.NewFromSeed("demo")
	tx := blockchain.Transaction{From: alice.Address, To: wallet.NewFromSeed("b").Address, Amount: 1, Nonce: 0}
	tx.Sign(alice)
	tx.Amount = 999
	if err := n.SubmitTx(&tx); err == nil {
		t.Fatal("forged transaction accepted")
	}
}

func TestNodePersistsChain(t *testing.T) {
	dir := t.TempDir()
	n := newNode(t, dir, "node-a")
	if _, err := n.Mine(); err != nil {
		t.Fatal(err)
	}
	height := n.chain.Height()
	again := newNode(t, dir, "node-a")
	if again.chain.Height() != height {
		t.Fatalf("height after restart %d, expected %d", again.chain.Height(), height)
	}
}

func TestNodeSyncAdoptsHeavierChain(t *testing.T) {
	a := newNode(t, t.TempDir(), "node-a")
	b := newNode(t, t.TempDir(), "node-b")
	for i := 0; i < 3; i++ {
		if _, err := a.Mine(); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(a.Handler())
	defer server.Close()
	b.AddPeer(server.URL)
	result, err := b.Sync()
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if replaced, _ := result["replaced"].(bool); !replaced {
		t.Fatal("heavier chain was not adopted")
	}
	if b.chain.Tip().Hash != a.chain.Tip().Hash {
		t.Fatal("tips differ after synchronization")
	}
	if b.chain.Height() != 3 {
		t.Fatalf("height %d", b.chain.Height())
	}
}

func TestNodeForkReturnsOrphanTransactionsToMempool(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	a := newNode(t, dirA, "node-a")
	b := newNode(t, dirB, "node-b")
	alice := wallet.NewFromSeed("demo")
	bob := wallet.NewFromSeed("bob")
	tx := blockchain.Transaction{From: alice.Address, To: bob.Address, Amount: 7, Fee: 1, Nonce: 0}
	tx.Sign(alice)
	if err := a.SubmitTx(&tx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := a.Mine(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		if _, err := b.Mine(); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(b.Handler())
	defer server.Close()
	a.AddPeer(server.URL)
	result, err := a.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if replaced, _ := result["replaced"].(bool); !replaced {
		t.Fatal("the heavier fork was not adopted")
	}
	if a.chain.Tip().Hash != b.chain.Tip().Hash {
		t.Fatal("node A did not switch to the chain of node B")
	}
	if a.mempool.Len() == 0 {
		t.Fatal("transaction from the losing branch was not returned to the mempool")
	}
}

func TestNodeDoesNotAdoptLighterChain(t *testing.T) {
	a := newNode(t, t.TempDir(), "node-a")
	b := newNode(t, t.TempDir(), "node-b")
	for i := 0; i < 3; i++ {
		if _, err := a.Mine(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.Mine(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(b.Handler())
	defer server.Close()
	a.AddPeer(server.URL)
	tip := a.chain.Tip().Hash
	result, err := a.Sync()
	if err != nil {
		t.Fatal(err)
	}
	if replaced, _ := result["replaced"].(bool); replaced {
		t.Fatal("node adopted a chain with less work")
	}
	if a.chain.Tip().Hash != tip {
		t.Fatal("tip changed unexpectedly")
	}
}

func TestNodeHTTPAPI(t *testing.T) {
	n := newNode(t, t.TempDir(), "node-a")
	if _, err := n.Mine(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(n.Handler())
	defer server.Close()

	status := getJSONMap(t, server.URL+"/status")
	if status["height"].(float64) != 1 {
		t.Fatalf("unexpected height %v", status["height"])
	}
	chain := getJSONMap(t, server.URL+"/chain")
	blocks := chain["blocks"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("chain endpoint returned %d blocks", len(blocks))
	}
	verify := getJSONMap(t, server.URL+"/verify")
	if valid, _ := verify["valid"].(bool); !valid {
		t.Fatal("verify endpoint reported an invalid chain")
	}
	headers := getJSONMap(t, server.URL+"/headers")
	if len(headers["headers"].([]any)) != 2 {
		t.Fatal("headers endpoint returned the wrong number of headers")
	}
}

func TestNodeProofEndpoint(t *testing.T) {
	n := newNode(t, t.TempDir(), "node-a")
	tx := blockchain.Transaction{From: blockchain.CoinbaseFrom, To: n.WalletAddress(), Amount: 50, Data: "probe"}
	block := blockchain.NewBlock(1, n.chain.Tip().Hash, 1, 2, n.WalletAddress(),
		[]blockchain.Transaction{tx})
	block.Mine()
	if _, err := n.IngestBlock(block, false); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(n.Handler())
	defer server.Close()
	proof := getJSONMap(t, fmt.Sprintf("%s/proof?height=1&index=0", server.URL))
	root, _ := proof["merkle_root"].(string)
	if root == "" {
		t.Fatal("missing merkle root")
	}
	if headerHash, _ := proof["header_hash"].(string); headerHash != block.Hash {
		t.Fatal("proof is served for the wrong block")
	}
}

func TestNodeRejectsInvalidBlockOverHTTP(t *testing.T) {
	n := newNode(t, t.TempDir(), "node-a")
	block := blockchain.NewBlock(1, n.chain.Tip().Hash, 1, 2, n.WalletAddress(),
		[]blockchain.Transaction{{From: blockchain.CoinbaseFrom, To: n.WalletAddress(), Amount: 10_000, Data: "bad"}})
	block.Mine()
	payload, _ := json.Marshal(block)
	resp, err := httpPost(n, "/ingest/block?relay=0", payload)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func getJSONMap(t *testing.T, url string) map[string]any {
	t.Helper()
	resp, err := httpGet(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBroadcastToPeer(t *testing.T) {
	b := newNode(t, t.TempDir(), "node-b")
	server := httptest.NewServer(b.Handler())
	defer server.Close()
	a := newNode(t, t.TempDir(), "node-a", server.URL)
	alice := wallet.NewFromSeed("demo")
	tx := blockchain.Transaction{From: alice.Address, To: wallet.NewFromSeed("bob").Address, Amount: 2, Fee: 1, Nonce: 0}
	tx.Sign(alice)
	if err := a.SubmitTx(&tx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return b.mempool.Len() == 1 })
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met in time")
}

func httpGet(url string) (*http.Response, error) {
	return http.Get(url)
}

func httpPost(n *Node, path string, body []byte) (*http.Response, error) {
	req := httptest.NewRequest("POST", path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	n.Handler().ServeHTTP(rec, req)
	return rec.Result(), nil
}
