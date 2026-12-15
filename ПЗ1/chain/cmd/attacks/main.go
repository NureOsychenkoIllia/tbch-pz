// Command attacks demonstrates five attacks and the node response.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"tbc/chain/internal/blockchain"
	"tbc/chain/internal/wallet"
)

var nodeURL string

func main() {
	flag.StringVar(&nodeURL, "node", "http://127.0.0.1:8081", "URL вузла")
	caseNum := flag.Int("case", 0, "номер атаки 1..5 (0 — усі)")
	seed := flag.String("seed", "demo", "seed гаманця зловмисника")
	flag.Parse()
	_ = seed

	cases := []func(){nil, attack1, attack2, attack3, attack4, attack5}
	if *caseNum == 0 {
		for i := 1; i < len(cases); i++ {
			cases[i]()
			fmt.Println()
		}
		return
	}
	if *caseNum < 1 || *caseNum >= len(cases) {
		fmt.Fprintln(os.Stderr, "case must be between 1 and 5")
		os.Exit(2)
	}
	cases[*caseNum]()
}

func title(n int, text string) {
	fmt.Printf("=== ATTACK %d: %s ===\n", n, text)
}

func attack1() {
	title(1, "change the amount in a transaction of an old block")
	chain := fetchChain()
	if chain.Height() < 3 {
		fatalf("the chain must contain at least 4 blocks, current height %d", chain.Height())
	}
	block := chain.Blocks[2]
	tx := firstUserTx(block)
	old := tx.Amount
	tx.Amount = old + 900_000
	fmt.Printf("attacker: block #2, tx %s… amount %d -> %d\n", tx.ID()[:12], old, tx.Amount)
	showVerification(chain)
}

func attack2() {
	title(2, "change block data and recompute the block hash")
	chain := fetchChain()
	if chain.Height() < 3 {
		fatalf("the chain must contain at least 4 blocks, current height %d", chain.Height())
	}
	block := chain.Blocks[2]
	old := block.Header.Timestamp
	block.Header.Timestamp = old + 3600
	fmt.Printf("attacker: block #2 timestamp %d -> %d\n", old, block.Header.Timestamp)
	fmt.Println("attacker: recomputing merkle root, block hash and nonce...")
	block.Header.MerkleRoot = blockchain.MerkleRootHex(block.Transactions)
	block.Hash = block.ComputeHash()
	tries := block.Mine()
	fmt.Printf("attacker: block re-mined in %d attempts, new hash %s…\n", tries, block.Hash[:16])
	showVerification(chain)
}

func attack3() {
	title(3, "transaction with a forged signature")
	w := wallet.NewFromSeed("demo")
	acc := fetchAccount(w.Address)
	tx := blockchain.Transaction{From: w.Address, To: wallet.NewFromSeed("mallory").Address,
		Amount: 10, Fee: 1, Nonce: acc.Nonce}
	tx.Sign(w)
	tx.Signature[10] ^= 0xFF
	fmt.Printf("attacker: signature byte 10 flipped, tx %s…\n", tx.ID()[:12])
	status, body := post("/tx", tx)
	fmt.Printf("system: HTTP %d %s\n", status, body)
}

func attack4() {
	title(4, "double spend: two transactions for the whole balance")
	w := wallet.NewFromSeed("demo")
	acc := fetchAccount(w.Address)
	fmt.Printf("attacker: balance %d, next nonce %d\n", acc.Balance, acc.Nonce)
	to := wallet.NewFromSeed("mallory").Address
	first := blockchain.Transaction{From: w.Address, To: to, Amount: acc.Balance, Fee: 0, Nonce: acc.Nonce}
	first.Sign(w)
	second := blockchain.Transaction{From: w.Address, To: to, Amount: acc.Balance, Fee: 0, Nonce: acc.Nonce + 1}
	second.Sign(w)

	status, body := post("/tx", first)
	fmt.Printf("system: first tx  HTTP %d %s\n", status, body)
	status, body = post("/tx", second)
	fmt.Printf("system: second tx HTTP %d %s\n", status, body)
}

func attack5() {
	title(5, "replay of an already confirmed transaction")
	chain := fetchChain()
	var confirmed *blockchain.Transaction
	for _, b := range chain.Blocks {
		for i := range b.Transactions {
			if !b.Transactions[i].IsCoinbase() {
				tx := b.Transactions[i]
				confirmed = &tx
			}
		}
	}
	if confirmed == nil {
		fmt.Println("attacker: no confirmed transfer yet, creating one")
		w := wallet.NewFromSeed("demo")
		acc := fetchAccount(w.Address)
		tx := blockchain.Transaction{From: w.Address, To: wallet.NewFromSeed("bob").Address,
			Amount: 5, Fee: 1, Nonce: acc.Nonce}
		tx.Sign(w)
		status, body := post("/tx", tx)
		fmt.Printf("system: new tx HTTP %d %s\n", status, body)
		callPost("/mine", nil)
		confirmed = &tx
	}
	fmt.Printf("attacker: resending confirmed tx %s…\n", confirmed.ID()[:12])
	status, body := post("/tx", *confirmed)
	fmt.Printf("system: HTTP %d %s\n", status, body)
}

func firstUserTx(b *blockchain.Block) *blockchain.Transaction {
	for i := range b.Transactions {
		if !b.Transactions[i].IsCoinbase() {
			return &b.Transactions[i]
		}
	}
	return &b.Transactions[0]
}

func showVerification(chain *blockchain.Chain) {
	status, body := post("/verify", map[string]any{"chain": chain})
	var resp map[string]any
	_ = json.Unmarshal([]byte(body), &resp)
	if valid, _ := resp["valid"].(bool); valid {
		fmt.Printf("system: HTTP %d chain is VALID (attack was not detected)\n", status)
		return
	}
	fmt.Printf("system: HTTP %d chain is INVALID\nsystem: %v\n", status, resp["error"])
}

func fetchChain() *blockchain.Chain {
	var c blockchain.Chain
	callGet("/chain", &c)
	return &c
}

type accountView struct {
	Balance uint64 `json:"balance"`
	Nonce   uint64 `json:"nonce"`
}

func fetchAccount(addr string) accountView {
	var a accountView
	callGet("/account/"+addr, &a)
	return a
}

func callGet(path string, out any) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(nodeURL + path)
	if err != nil {
		fatalf("%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fatalf("%s: %s", resp.Status, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		fatalf("%v", err)
	}
}

func callPost(path string, payload any) string {
	_, body := post(path, payload)
	return body
}

func post(path string, payload any) (int, string) {
	var reader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			fatalf("%v", err)
		}
		reader = bytes.NewReader(data)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Post(nodeURL+path, "application/json", reader)
	if err != nil {
		fatalf("%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(body))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
