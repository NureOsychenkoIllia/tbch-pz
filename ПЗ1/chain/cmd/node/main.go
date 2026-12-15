// Command node runs a blockchain node.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"tbc/chain/internal/blockchain"
	"tbc/chain/internal/node"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "адреса REST API вузла")
	id := flag.String("id", "", "ідентифікатор вузла (типово — адреса)")
	dataDir := flag.String("data", "data/node1", "тека для збереження ланцюга")
	peers := flag.String("peers", "", "адреси сусідів через кому")
	seed := flag.String("seed", "", "seed гаманця вузла (для винагороди)")
	difficulty := flag.Uint("difficulty", 3, "початкова складність (кількість шістнадцяткових нулів)")
	targetBlock := flag.Int64("target-block", 10, "цільовий час блоку, секунд")
	adjustEvery := flag.Uint64("adjust-every", 10, "коригувати складність кожні K блоків")
	subsidy := flag.Uint64("subsidy", 50, "фіксована винагорода майнера")
	autoMine := flag.Duration("auto-mine", 0, "автоматично майнити із заданим інтервалом, напр. 2s")
	flag.Parse()

	params := blockchain.DefaultParams()
	params.InitialDifficulty = uint32(*difficulty)
	params.TargetBlockSeconds = *targetBlock
	params.AdjustEvery = *adjustEvery
	params.Subsidy = *subsidy
	params.GenesisAddress = blockchain.DefaultParams().GenesisAddress

	var peerList []string
	if *peers != "" {
		peerList = strings.Split(*peers, ",")
	}
	n, err := node.New(node.Config{
		ID:       *id,
		Addr:     *addr,
		DataDir:  *dataDir,
		Peers:    peerList,
		Seed:     *seed,
		Params:   params,
		AutoMine: *autoMine,
	})
	if err != nil {
		log.Fatalf("node: %v", err)
	}
	log.Printf("node %s listening on http://%s", n.WalletAddress()[:12], *addr)
	log.Printf("genesis=%s difficulty=%d target=%ds adjust=%d peers=%v",
		n.ChainGenesis(), params.InitialDifficulty, params.TargetBlockSeconds, params.AdjustEvery, peerList)
	if *autoMine > 0 {
		n.StartAutoMining(*autoMine)
	}

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		fmt.Println("\nshutting down")
		os.Exit(0)
	}()

	if err := n.StartHTTP(); err != nil {
		log.Fatal(err)
	}
}
