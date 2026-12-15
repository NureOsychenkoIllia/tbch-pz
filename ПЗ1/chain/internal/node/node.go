// Package node implements the HTTP node: REST API, mempool, mining, peer sync
// and fork choice.
package node

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"tbc/chain/internal/blockchain"
	"tbc/chain/internal/wallet"
)

// Config holds node startup parameters.
type Config struct {
	ID         string
	Addr       string
	DataDir    string
	Peers      []string
	Seed       string
	Params     blockchain.Params
	AutoMine   time.Duration
	MaxTxBlock int
}

// Node is the node state.
type Node struct {
	cfg     Config
	wallet  *wallet.Wallet
	chain   *blockchain.Chain
	mempool *blockchain.Mempool

	mu    sync.RWMutex // захищає chain, mempool, peers
	mine  sync.Mutex
	peers map[string]bool
	path  string
}

// New loads the chain from disk or creates it.
func New(cfg Config) (*Node, error) {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:8081"
	}
	if cfg.ID == "" {
		cfg.ID = cfg.Addr
	}
	if cfg.Seed == "" {
		cfg.Seed = "node-" + cfg.ID
	}
	if cfg.MaxTxBlock == 0 {
		cfg.MaxTxBlock = cfg.Params.MaxTxPerBlock
	}
	n := &Node{
		cfg:     cfg,
		wallet:  wallet.NewFromSeed(cfg.Seed),
		mempool: blockchain.NewMempool(),
		peers:   make(map[string]bool),
		path:    cfg.DataDir + "/chain.json",
	}
	for _, p := range cfg.Peers {
		if p = normalizePeer(p); p != "" {
			n.peers[p] = true
		}
	}
	loaded, err := blockchain.LoadChain(n.path)
	switch {
	case err == nil:
		if loaded.Params != cfg.Params {
			return nil, fmt.Errorf("saved chain parameters differ from the node configuration")
		}
		n.chain = loaded
	case errors.Is(err, os.ErrNotExist):
		n.chain = blockchain.NewChain(cfg.Params)
		if err := n.chain.Save(n.path); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("cannot load chain: %w", err)
	}
	return n, nil
}

// WalletAddress is the miner reward address.
func (n *Node) WalletAddress() string { return n.wallet.Address }

// ChainGenesis returns the genesis hash.
func (n *Node) ChainGenesis() string { return n.chain.Blocks[0].Hash }

func normalizePeer(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "http://") && !strings.HasPrefix(p, "https://") {
		p = "http://" + p
	}
	return p
}

// PeerList returns known peers.
func (n *Node) PeerList() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	out := make([]string, 0, len(n.peers))
	for p := range n.peers {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// AddPeer registers a peer.
func (n *Node) AddPeer(p string) string {
	p = normalizePeer(p)
	if p == "" {
		return ""
	}
	n.mu.Lock()
	n.peers[p] = true
	n.mu.Unlock()
	return p
}

// RemovePeer drops a peer.
func (n *Node) RemovePeer(p string) {
	p = normalizePeer(p)
	n.mu.Lock()
	delete(n.peers, p)
	n.mu.Unlock()
}

// Mine builds and mines one block from the mempool.
func (n *Node) Mine() (*blockchain.Block, error) {
	n.mine.Lock()
	defer n.mine.Unlock()

	var block *blockchain.Block
	for attempt := 0; attempt < 3; attempt++ {
		n.mu.RLock()
		height := n.chain.Height()
		parent := n.chain.Tip()
		difficulty, err := n.chain.ExpectedDifficulty(height + 1)
		if err != nil {
			n.mu.RUnlock()
			return nil, err
		}
		selected := n.mempool.Select(n.cfg.MaxTxBlock)
		n.mu.RUnlock()

		fees := uint64(0)
		for i := range selected {
			fees += selected[i].Fee
		}
		coinbase := blockchain.Transaction{
			From:   blockchain.CoinbaseFrom,
			To:     n.wallet.Address,
			Amount: n.cfg.Params.Subsidy + fees,
			Data:   fmt.Sprintf("block-%d", height+1),
		}
		txs := append([]blockchain.Transaction{coinbase}, selected...)
		block = blockchain.NewBlock(height+1, parent.Hash, time.Now().Unix(), difficulty, n.wallet.Address, txs)
		block.Mine()

		n.mu.Lock()
		if n.chain.Height() != height {
			n.mu.Unlock()
			continue // tip changed, retry
		}
		err = n.chain.AddBlock(block)
		if err != nil {
			n.mu.Unlock()
			return nil, err
		}
		ids := make([]string, 0, len(selected))
		for i := range selected {
			ids = append(ids, selected[i].ID())
		}
		n.mempool.Remove(ids)
		if err := n.chain.Save(n.path); err != nil {
			log.Printf("save failed: %v", err)
		}
		n.mu.Unlock()
		go n.broadcastBlock(block)
		return block, nil
	}
	return nil, errors.New("could not mine: the chain tip kept changing")
}

// SubmitTx adds a transaction to the mempool.
func (n *Node) SubmitTx(tx *blockchain.Transaction) error {
	n.mu.Lock()
	err := n.mempool.Add(n.chain, tx)
	n.mu.Unlock()
	if err != nil {
		return err
	}
	go n.broadcastTx(tx)
	return nil
}

// IngestTx accepts a peer transaction and optionally relays it.
func (n *Node) IngestTx(tx *blockchain.Transaction, relay bool) error {
	n.mu.Lock()
	err := n.mempool.Add(n.chain, tx)
	n.mu.Unlock()
	if err == nil && relay {
		go n.broadcastTx(tx)
	}
	return err
}

// IngestBlock appends a block or triggers a sync on a fork.
func (n *Node) IngestBlock(b *blockchain.Block, relay bool) (string, error) {
	n.mu.Lock()
	for _, existing := range n.chain.Blocks {
		if existing.Hash == b.Hash {
			n.mu.Unlock()
			return "known", nil
		}
	}
	height := n.chain.Height()
	if b.Header.Index == height+1 {
		if err := n.chain.AddBlock(b); err != nil {
			n.mu.Unlock()
			return "rejected", err
		}
		ids := make([]string, 0, len(b.Transactions))
		for i := range b.Transactions {
			ids = append(ids, b.Transactions[i].ID())
		}
		n.mempool.Remove(ids)
		if err := n.chain.Save(n.path); err != nil {
			log.Printf("save failed: %v", err)
		}
		n.mu.Unlock()
		if relay {
			go n.broadcastBlock(b)
		}
		return "accepted", nil
	}
	n.mu.Unlock()

	go n.Sync()
	if b.Header.Index <= height {
		return "fork", fmt.Errorf("block does not extend the local chain; synchronization started")
	}
	return "ahead", fmt.Errorf("block is ahead of the local chain; synchronization started")
}

// Sync adopts the peer chain with the most work.
func (n *Node) Sync() (map[string]any, error) {
	type peerChain struct {
		url   string
		chain *blockchain.Chain
		work  string
	}
	var candidates []peerChain
	for _, p := range n.PeerList() {
		chain, err := fetchChain(p)
		if err != nil {
			continue
		}
		candidates = append(candidates, peerChain{url: p, chain: chain, work: chain.TotalWork().String()})
	}
	if len(candidates) == 0 {
		return nil, errors.New("no peers returned a valid chain")
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.chain.TotalWork().Cmp(best.chain.TotalWork()) > 0 {
			best = c
		}
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	before := n.chain.TotalWork().String()
	replaced, dropped, err := n.chain.ReplaceIfBetter(best.chain)
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"best_peer":       best.url,
		"peer_work":       best.work,
		"local_work":      before,
		"replaced":        replaced,
		"height":          n.chain.Height(),
		"dropped_txs":     len(dropped),
		"readded_to_pool": 0,
	}
	if replaced {
		n.mempool.PurgeConfirmed(n.chain)
		result["readded_to_pool"] = n.mempool.Readd(n.chain, dropped)
		if err := n.chain.Save(n.path); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func fetchChain(peer string) (*blockchain.Chain, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(peer + "/chain")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("peer %s returned %s", peer, resp.Status)
	}
	var c blockchain.Chain
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("peer chain is invalid: %w", err)
	}
	return &c, nil
}

func (n *Node) broadcastTx(tx *blockchain.Transaction) {
	payload, _ := json.Marshal(tx)
	for _, p := range n.PeerList() {
		go postJSON(p+"/ingest/tx?relay=1", payload, nil)
	}
}

func (n *Node) broadcastBlock(b *blockchain.Block) {
	payload, _ := json.Marshal(b)
	for _, p := range n.PeerList() {
		go postJSON(p+"/ingest/block?relay=1", payload, nil)
	}
}

func postJSON(url string, body []byte, out any) error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// StartAutoMining mines periodically.
func (n *Node) StartAutoMining(interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := n.Mine(); err != nil {
				log.Printf("auto-mine: %v", err)
			}
		}
	}()
}

// StartHTTP serves the REST API.
func (n *Node) StartHTTP() error {
	return http.ListenAndServe(n.cfg.Addr, n.Handler())
}

// Handler returns the node router.
func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /status", n.handleStatus)
	mux.HandleFunc("GET /wallet", n.handleWallet)
	mux.HandleFunc("GET /chain", n.handleChain)
	mux.HandleFunc("GET /blocks", n.handleBlocks)
	mux.HandleFunc("GET /account/{addr}", n.handleAccount)
	mux.HandleFunc("GET /balance/{addr}", n.handleBalance)
	mux.HandleFunc("GET /txpool", n.handleTxPool)
	mux.HandleFunc("GET /tx/{id}", n.handleGetTx)
	mux.HandleFunc("POST /tx", n.handleSubmitTx)
	mux.HandleFunc("POST /mine", n.handleMine)
	mux.HandleFunc("GET /verify", n.handleVerify)
	mux.HandleFunc("POST /verify", n.handleVerify)
	mux.HandleFunc("GET /peers", n.handlePeers)
	mux.HandleFunc("POST /peers", n.handleAddPeer)
	mux.HandleFunc("DELETE /peers", n.handleRemovePeer)
	mux.HandleFunc("POST /sync", n.handleSync)
	mux.HandleFunc("POST /ingest/tx", n.handleIngestTx)
	mux.HandleFunc("POST /ingest/block", n.handleIngestBlock)
	mux.HandleFunc("GET /proof", n.handleProof)
	mux.HandleFunc("GET /headers", n.handleHeaders)
	mux.HandleFunc("GET /explorer", n.handleExplorer)
	mux.HandleFunc("GET /", n.handleExplorer)
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, code int, err error) {
	var rej *blockchain.RejectError
	if errors.As(err, &rej) {
		writeJSON(w, code, map[string]any{"error": rej.Msg, "code": rej.Code})
		return
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (n *Node) snapshotStatus() map[string]any {
	n.mu.RLock()
	defer n.mu.RUnlock()
	peers := make([]string, 0, len(n.peers))
	for p := range n.peers {
		peers = append(peers, p)
	}
	sort.Strings(peers)
	return map[string]any{
		"node":       n.cfg.ID,
		"address":    n.wallet.Address,
		"height":     n.chain.Height(),
		"tip":        n.chain.Tip().Hash,
		"total_work": n.chain.TotalWork().String(),
		"difficulty": n.chain.Tip().Header.Difficulty,
		"mempool":    n.mempool.Len(),
		"peers":      peers,
		"genesis":    n.chain.Blocks[0].Hash,
	}
}

func (n *Node) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, n.snapshotStatus())
}

func (n *Node) handleWallet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"address": n.wallet.Address})
}

func (n *Node) handleChain(w http.ResponseWriter, r *http.Request) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	writeJSON(w, 200, n.chain)
}

func (n *Node) handleBlocks(w http.ResponseWriter, r *http.Request) {
	from, limit := int64(0), int64(50)
	fmt.Sscanf(r.URL.Query().Get("from"), "%d", &from)
	fmt.Sscanf(r.URL.Query().Get("limit"), "%d", &limit)
	n.mu.RLock()
	defer n.mu.RUnlock()
	blocks := make([]*blockchain.Block, 0)
	for i := from; i < int64(len(n.chain.Blocks)) && int64(len(blocks)) < limit; i++ {
		blocks = append(blocks, n.chain.Blocks[i])
	}
	writeJSON(w, 200, map[string]any{"height": n.chain.Height(), "blocks": blocks})
}

func (n *Node) handleAccount(w http.ResponseWriter, r *http.Request) {
	addr := r.PathValue("addr")
	state, err := n.chainState()
	if err != nil {
		writeError(w, 500, err)
		return
	}
	acc := state[addr]
	if acc == nil {
		acc = &blockchain.Account{}
	}
	writeJSON(w, 200, map[string]any{"address": addr, "balance": acc.Balance, "nonce": acc.Nonce})
}

func (n *Node) handleBalance(w http.ResponseWriter, r *http.Request) {
	addr := r.PathValue("addr")
	balance, err := n.chainBalance(addr)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"address": addr, "balance": balance})
}

func (n *Node) chainState() (map[string]*blockchain.Account, error) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.chain.State()
}

func (n *Node) chainBalance(addr string) (uint64, error) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.chain.Balance(addr)
}

func (n *Node) handleTxPool(w http.ResponseWriter, r *http.Request) {
	n.mu.RLock()
	txs := n.mempool.All()
	n.mu.RUnlock()
	writeJSON(w, 200, map[string]any{"count": len(txs), "transactions": txs})
}

func (n *Node) handleGetTx(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, b := range n.chain.Blocks {
		for i := range b.Transactions {
			if b.Transactions[i].ID() == id {
				writeJSON(w, 200, map[string]any{"status": "confirmed", "block": b.Header.Index, "transaction": b.Transactions[i]})
				return
			}
		}
	}
	for _, tx := range n.mempool.All() {
		if tx.ID() == id {
			writeJSON(w, 200, map[string]any{"status": "pending", "transaction": tx})
			return
		}
	}
	writeJSON(w, 404, map[string]string{"error": "transaction not found"})
}

func (n *Node) handleSubmitTx(w http.ResponseWriter, r *http.Request) {
	var tx blockchain.Transaction
	if err := json.NewDecoder(r.Body).Decode(&tx); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if err := n.SubmitTx(&tx); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "accepted", "tx_id": tx.ID()})
}

func (n *Node) handleMine(w http.ResponseWriter, r *http.Request) {
	block, err := n.Mine()
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "mined", "block": block})
}

func (n *Node) handleVerify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Chain *blockchain.Chain `json:"chain"`
	}
	n.mu.RLock()
	local := n.chain
	n.mu.RUnlock()
	target := local
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if body.Chain != nil {
		target = body.Chain
	}
	if err := target.Validate(); err != nil {
		writeJSON(w, 200, map[string]any{"valid": false, "error": err.Error(), "height": target.Height()})
		return
	}
	writeJSON(w, 200, map[string]any{"valid": true, "height": target.Height(), "total_work": target.TotalWork().String()})
}

func (n *Node) handlePeers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"peers": n.PeerList()})
}

func (n *Node) handleAddPeer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
		return
	}
	peer := n.AddPeer(body.URL)
	if peer == "" {
		writeJSON(w, 400, map[string]string{"error": "empty peer URL"})
		return
	}
	writeJSON(w, 200, map[string]any{"peers": n.PeerList()})
}

func (n *Node) handleRemovePeer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
		return
	}
	n.RemovePeer(body.URL)
	writeJSON(w, 200, map[string]any{"peers": n.PeerList()})
}

func (n *Node) handleSync(w http.ResponseWriter, r *http.Request) {
	result, err := n.Sync()
	if err != nil {
		writeError(w, 502, err)
		return
	}
	writeJSON(w, 200, result)
}

func (n *Node) handleIngestTx(w http.ResponseWriter, r *http.Request) {
	var tx blockchain.Transaction
	if err := json.NewDecoder(r.Body).Decode(&tx); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
		return
	}
	relay := r.URL.Query().Get("relay") != "0"
	if err := n.IngestTx(&tx, relay); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "accepted", "tx_id": tx.ID()})
}

func (n *Node) handleIngestBlock(w http.ResponseWriter, r *http.Request) {
	var b blockchain.Block
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
		return
	}
	relay := r.URL.Query().Get("relay") != "0"
	status, err := n.IngestBlock(&b, relay)
	if err != nil {
		writeJSON(w, 409, map[string]string{"status": status, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"status": status})
}

func (n *Node) handleHeaders(w http.ResponseWriter, r *http.Request) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	type headerView struct {
		blockchain.Header
		Hash string `json:"hash"`
	}
	out := make([]headerView, 0, len(n.chain.Blocks))
	for _, b := range n.chain.Blocks {
		out = append(out, headerView{Header: b.Header, Hash: b.Hash})
	}
	writeJSON(w, 200, map[string]any{"headers": out})
}

func (n *Node) handleProof(w http.ResponseWriter, r *http.Request) {
	var height int
	var index int
	fmt.Sscanf(r.URL.Query().Get("height"), "%d", &height)
	fmt.Sscanf(r.URL.Query().Get("index"), "%d", &index)
	txID := r.URL.Query().Get("tx")
	n.mu.RLock()
	defer n.mu.RUnlock()
	if height < 0 || height >= len(n.chain.Blocks) {
		writeJSON(w, 404, map[string]string{"error": "block not found"})
		return
	}
	b := n.chain.Blocks[height]
	if txID != "" {
		index = -1
		for i := range b.Transactions {
			if b.Transactions[i].ID() == txID {
				index = i
				break
			}
		}
	}
	proof, err := blockchain.BuildProof(b.Transactions, index)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"height":      height,
		"header":      b.Header,
		"header_hash": b.Hash,
		"merkle_root": b.Header.MerkleRoot,
		"proof":       proof,
	})
}

func (n *Node) handleExplorer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, explorerHTML)
}

// explorerHTML is a minimal block explorer over the REST API.
const explorerHTML = `<!doctype html>
<html lang="uk"><head><meta charset="utf-8"><title>Оглядач блоків</title>
<style>
body{font-family:system-ui,sans-serif;margin:2rem;background:#0f172a;color:#e2e8f0}
h1{font-size:1.4rem} .card{background:#1e293b;border-radius:10px;padding:1rem;margin:.8rem 0}
.muted{color:#94a3b8;font-size:.85rem} code{color:#7dd3fc;word-break:break-all}
table{width:100%;border-collapse:collapse;font-size:.85rem}
td,th{padding:.3rem .4rem;border-bottom:1px solid #334155;text-align:left}
</style></head><body>
<h1>Оглядач блоків</h1><div id="status" class="muted">завантаження…</div>
<div id="chain"></div>
<script>
async function load(){
  const s=await (await fetch('/status')).json();
  document.getElementById('status').textContent =
    'вузол '+s.node+' · висота '+s.height+' · складність '+s.difficulty+' · мемпул '+s.mempool+' · робота '+s.total_work;
  const c=await (await fetch('/chain')).json();
  const host=document.getElementById('chain'); host.innerHTML='';
  [...c.blocks].reverse().forEach(b=>{
    const d=document.createElement('div'); d.className='card';
    d.innerHTML='<b>Блок '+b.header.index+'</b> <span class="muted">'+new Date(b.header.timestamp*1000).toLocaleString()+'</span><br>'+
      '<span class="muted">hash</span> <code>'+b.hash+'</code><br>'+
      '<span class="muted">prev</span> <code>'+b.header.prev_hash+'</code><br>'+
      '<span class="muted">merkle</span> <code>'+b.header.merkle_root+'</code> '+
      '<span class="muted">nonce '+b.header.nonce+' · d='+b.header.difficulty+'</span>'+
      '<table><tr><th>Від</th><th>До</th><th>Сума</th><th>Комісія</th><th>Nonce</th></tr>'+
      b.transactions.map(t=>'<tr><td><code>'+t.from.slice(0,14)+'</code></td><td><code>'+t.to.slice(0,14)+
      '</code></td><td>'+t.amount+'</td><td>'+t.fee+'</td><td>'+t.nonce+'</td></tr>').join('')+'</table>';
    host.appendChild(d);
  });
}
load(); setInterval(load, 4000);
</script></body></html>`
