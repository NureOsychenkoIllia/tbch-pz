// Command chainctl is a CLI client for the node REST API.
package main

import (
	"bytes"
	"encoding/hex"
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

const defaultNode = "http://127.0.0.1:8081"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "status":
		cmdStatus(os.Args[2:])
	case "wallet":
		cmdWallet(os.Args[2:])
	case "balance":
		cmdBalance(os.Args[2:])
	case "send":
		cmdSend(os.Args[2:])
	case "mine":
		cmdMine(os.Args[2:])
	case "chain":
		cmdChain(os.Args[2:])
	case "verify":
		cmdVerify(os.Args[2:])
	case "peer":
		cmdPeer(os.Args[2:])
	case "sync":
		cmdSync(os.Args[2:])
	case "proof":
		cmdProof(os.Args[2:])
	case "lightverify":
		cmdLightVerify(os.Args[2:])
	case "txpool":
		cmdTxPool(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
	}
}

func usage() {
	fmt.Print(`chainctl — клієнт вузла блокчейну

  status   --node URL                 стан вузла
  wallet   new [--seed S]             створити гаманець (або відновити з seed)
  balance  --address A                баланс адреси
  send     --seed S --to A --amount N [--fee N] [--data D]
                                      підписати й надіслати транзакцію
  mine                                намайнити блок із мемпулу
  chain    [--limit N] [--json]       показати ланцюг
  verify                              повна перевірка ланцюга вузлом
  peer     add|rm|list [URL]          керування сусідами
  sync                                синхронізуватися з мережею
  proof    --height H (--index I | --tx ID) [--out FILE]
                                      доказ Меркла для транзакції
  lightverify --headers FILE --proof FILE
                                      перевірка доказу «легким» клієнтом
  txpool                              вміст мемпулу
`)
	os.Exit(0)
}

func cmdStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	fs.Parse(args)
	var out map[string]any
	must(getJSON(*node+"/status", &out))
	fmt.Printf("node        %v\n", out["node"])
	fmt.Printf("address     %v\n", out["address"])
	fmt.Printf("height      %v\n", out["height"])
	fmt.Printf("tip         %v\n", out["tip"])
	fmt.Printf("difficulty  %v\n", out["difficulty"])
	fmt.Printf("total work  %v\n", out["total_work"])
	fmt.Printf("mempool     %v\n", out["mempool"])
	fmt.Printf("peers       %v\n", out["peers"])
}

func cmdWallet(args []string) {
	if len(args) == 0 || args[0] != "new" {
		fmt.Fprintln(os.Stderr, "usage: chainctl wallet new [--seed S]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet("wallet new", flag.ExitOnError)
	seed := fs.String("seed", "", "детермінований seed")
	fs.Parse(args[1:])
	var w *wallet.Wallet
	if *seed != "" {
		w = wallet.NewFromSeed(*seed)
	} else {
		var err error
		w, err = wallet.New()
		must(err)
	}
	fmt.Printf("address     %s\n", w.Address)
	fmt.Printf("public key  %s\n", hex.EncodeToString(w.Public))
	fmt.Printf("private key %s\n", w.PrivateHex())
}

func cmdBalance(args []string) {
	fs := flag.NewFlagSet("balance", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	addr := fs.String("address", "", "адреса")
	fs.Parse(args)
	if *addr == "" {
		fatal("--address is required")
	}
	var out map[string]any
	must(getJSON(fmt.Sprintf("%s/account/%s", *node, *addr), &out))
	fmt.Printf("address %s\nbalance %v\nnonce   %v\n", *addr, out["balance"], out["nonce"])
}

func cmdSend(args []string) {
	fs := flag.NewFlagSet("send", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	seed := fs.String("seed", "", "seed гаманця")
	key := fs.String("key", "", "закритий ключ у hex")
	to := fs.String("to", "", "адреса отримувача")
	amount := fs.Uint64("amount", 0, "сума")
	fee := fs.Uint64("fee", 1, "комісія")
	data := fs.String("data", "", "необов'язкові дані")
	fs.Parse(args)
	if *to == "" || *amount == 0 {
		fatal("--to and --amount are required")
	}
	var w *wallet.Wallet
	if *key != "" {
		parsed, err := wallet.FromPrivateHex(*key)
		must(err)
		w = parsed
	} else {
		if *seed == "" {
			fatal("either --seed or --key is required")
		}
		w = wallet.NewFromSeed(*seed)
	}
	var acc struct {
		Balance uint64 `json:"balance"`
		Nonce   uint64 `json:"nonce"`
	}
	must(getJSON(fmt.Sprintf("%s/account/%s", *node, w.Address), &acc))
	tx := blockchain.Transaction{
		From:   w.Address,
		To:     *to,
		Amount: *amount,
		Fee:    *fee,
		Nonce:  acc.Nonce,
		Data:   *data,
	}
	tx.Sign(w)
	var out map[string]any
	must(postJSON(*node+"/tx", tx, &out))
	fmt.Printf("from    %s\nnonce   %d\ntx id   %v\nstatus  %v\n", w.Address, tx.Nonce, out["tx_id"], out["status"])
}

func cmdMine(args []string) {
	fs := flag.NewFlagSet("mine", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	fs.Parse(args)
	var out struct {
		Status string           `json:"status"`
		Block  blockchain.Block `json:"block"`
	}
	must(postJSON(*node+"/mine", nil, &out))
	b := out.Block
	fmt.Printf("mined block #%d\nhash      %s\ntxs       %d\ndifficulty %d\nnonce     %d\n",
		b.Header.Index, b.Hash, len(b.Transactions), b.Header.Difficulty, b.Header.Nonce)
}

func cmdChain(args []string) {
	fs := flag.NewFlagSet("chain", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	limit := fs.Int("limit", 20, "скільки останніх блоків показати")
	asJSON := fs.Bool("json", false, "вивести JSON")
	fs.Parse(args)
	var out struct {
		Height uint64              `json:"height"`
		Blocks []*blockchain.Block `json:"blocks"`
	}
	must(getJSON(*node+"/blocks?limit=100000", &out))
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		must(enc.Encode(out))
		return
	}
	start := 0
	if *limit > 0 && len(out.Blocks) > *limit {
		start = len(out.Blocks) - *limit
	}
	fmt.Printf("height %d\n", out.Height)
	fmt.Printf("%-5s %-20s %-6s %-6s %s\n", "index", "timestamp", "txs", "diff", "hash")
	for _, b := range out.Blocks[start:] {
		ts := time.Unix(b.Header.Timestamp, 0).Format("2006-01-02 15:04:05")
		fmt.Printf("%-5d %-20s %-6d %-6d %s\n", b.Header.Index, ts, len(b.Transactions), b.Header.Difficulty, b.Hash)
	}
}

func cmdVerify(args []string) {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	fs.Parse(args)
	var out map[string]any
	must(postJSON(*node+"/verify", nil, &out))
	if valid, _ := out["valid"].(bool); valid {
		fmt.Printf("chain is valid\nheight %v\ntotal work %v\n", out["height"], out["total_work"])
		return
	}
	fmt.Printf("chain is INVALID\n%v\n", out["error"])
	os.Exit(1)
}

func cmdPeer(args []string) {
	if len(args) == 0 {
		fatal("usage: chainctl peer add|rm|list [URL]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("peer "+sub, flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	fs.Parse(args[1:])
	url := fs.Arg(0)
	var out map[string]any
	switch sub {
	case "add":
		if url == "" {
			fatal("peer URL is required")
		}
		must(postJSON(*node+"/peers", map[string]string{"url": url}, &out))
	case "rm":
		if url == "" {
			fatal("peer URL is required")
		}
		must(deleteJSON(*node+"/peers", map[string]string{"url": url}, &out))
	case "list":
		must(getJSON(*node+"/peers", &out))
	default:
		fatal("unknown peer command " + sub)
	}
	fmt.Printf("peers %v\n", out["peers"])
}

func cmdSync(args []string) {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	fs.Parse(args)
	var out map[string]any
	must(postJSON(*node+"/sync", nil, &out))
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	must(enc.Encode(out))
}

func cmdTxPool(args []string) {
	fs := flag.NewFlagSet("txpool", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	fs.Parse(args)
	var out struct {
		Count        int                      `json:"count"`
		Transactions []blockchain.Transaction `json:"transactions"`
	}
	must(getJSON(*node+"/txpool", &out))
	fmt.Printf("mempool: %d transaction(s)\n", out.Count)
	for i := range out.Transactions {
		tx := &out.Transactions[i]
		fmt.Printf("  %s  %s… → %s…  %d (fee %d, nonce %d)\n",
			tx.ID()[:12], tx.From[:10], tx.To[:10], tx.Amount, tx.Fee, tx.Nonce)
	}
}

func cmdProof(args []string) {
	fs := flag.NewFlagSet("proof", flag.ExitOnError)
	node := fs.String("node", defaultNode, "URL вузла")
	height := fs.Int("height", 1, "висота блоку")
	index := fs.Int("index", 0, "індекс транзакції")
	txID := fs.String("tx", "", "ідентифікатор транзакції")
	outFile := fs.String("out", "", "зберегти відповідь у файл")
	fs.Parse(args)
	url := fmt.Sprintf("%s/proof?height=%d&index=%d", *node, *height, *index)
	if *txID != "" {
		url = fmt.Sprintf("%s/proof?height=%d&tx=%s", *node, *height, *txID)
	}
	body, err := getRaw(url)
	must(err)
	var pretty bytes.Buffer
	must(json.Indent(&pretty, body, "", "  "))
	if *outFile != "" {
		must(os.WriteFile(*outFile, pretty.Bytes(), 0o644))
		fmt.Printf("proof written to %s\n", *outFile)
		return
	}
	fmt.Println(pretty.String())
}

func cmdLightVerify(args []string) {
	fs := flag.NewFlagSet("lightverify", flag.ExitOnError)
	headersFile := fs.String("headers", "", "файл із заголовками блоків")
	proofFile := fs.String("proof", "", "файл із доказом Меркла")
	fs.Parse(args)
	if *headersFile == "" || *proofFile == "" {
		fatal("--headers and --proof are required")
	}
	var headers struct {
		Headers []struct {
			blockchain.Header
			Hash string `json:"hash"`
		} `json:"headers"`
	}
	readJSONFile(*headersFile, &headers)
	var resp struct {
		Height     int                    `json:"height"`
		Header     blockchain.Header      `json:"header"`
		HeaderHash string                 `json:"header_hash"`
		MerkleRoot string                 `json:"merkle_root"`
		Proof      blockchain.MerkleProof `json:"proof"`
	}
	readJSONFile(*proofFile, &resp)
	if resp.Height < 0 || resp.Height >= len(headers.Headers) {
		fatal("block height is outside the headers file")
	}
	h := headers.Headers[resp.Height]
	if h.Hash != resp.HeaderHash || h.Header.MerkleRoot != resp.MerkleRoot {
		fatal("header does not match the proof")
	}
	prefix := strings.Repeat("0", int(h.Difficulty))
	if !strings.HasPrefix(h.Hash, prefix) {
		fatal("header hash does not satisfy proof of work")
	}
	must(blockchain.VerifyProof(resp.Proof.TxID, resp.MerkleRoot, resp.Proof.Steps))
	fmt.Printf("header #%d is valid (PoW %d zeros)\n", resp.Height, h.Difficulty)
	fmt.Printf("transaction %s is included in the block\n", resp.Proof.TxID)
	fmt.Printf("merkle root %s\n", resp.MerkleRoot)
	fmt.Printf("checked %d sibling hashes, %d bytes instead of the full block\n",
		len(resp.Proof.Steps), len(resp.Proof.Steps)*32)
}

func getJSON(url string, out any) error {
	body, err := getRaw(url)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func getRaw(url string) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func postJSON(url string, payload any, out any) error {
	return sendJSON(http.MethodPost, url, payload, out)
}

func deleteJSON(url string, payload any, out any) error {
	return sendJSON(http.MethodDelete, url, payload, out)
}

func sendJSON(method, url string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func readJSONFile(path string, out any) {
	data, err := os.ReadFile(path)
	must(err)
	must(json.Unmarshal(data, out))
}

func must(err error) {
	if err != nil {
		fatal(err.Error())
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "error:", msg)
	os.Exit(1)
}
