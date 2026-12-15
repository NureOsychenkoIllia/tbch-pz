// Command bench measures mining time at different difficulties.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"tbc/chain/internal/blockchain"
	"tbc/chain/internal/wallet"
)

func main() {
	levelsFlag := flag.String("levels", "2,3,4,5", "рівні складності через кому")
	runs := flag.Int("runs", 20, "кількість запусків на рівень")
	out := flag.String("out", "results/mining.csv", "файл із результатами")
	flag.Parse()

	var levels []uint32
	for _, part := range strings.Split(*levelsFlag, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 1 {
			fmt.Fprintf(os.Stderr, "invalid difficulty %q\n", part)
			os.Exit(2)
		}
		levels = append(levels, uint32(n))
	}

	miner := wallet.NewFromSeed("bench")
	file, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer file.Close()
	w := csv.NewWriter(file)
	defer w.Flush()
	_ = w.Write([]string{"difficulty", "run", "attempts", "milliseconds"})

	fmt.Printf("%-3s %-6s %-10s %-14s %-12s\n", "d", "runs", "mean, ms", "std, ms", "mean attempts")
	rate := 0.0
	for _, d := range levels {
		times := make([]float64, 0, *runs)
		attempts := make([]uint64, 0, *runs)
		for i := 0; i < *runs; i++ {
			tx := blockchain.Transaction{From: blockchain.CoinbaseFrom, To: miner.Address, Amount: 50,
				Data: fmt.Sprintf("bench-%d-%d-%d", d, i, time.Now().UnixNano())}
			b := blockchain.NewBlock(1, strings.Repeat("0", 64), time.Now().Unix(), d, miner.Address,
				[]blockchain.Transaction{tx})
			start := time.Now()
			tries := b.Mine()
			elapsed := time.Since(start)
			ms := float64(elapsed.Microseconds()) / 1000.0
			times = append(times, ms)
			attempts = append(attempts, tries)
			_ = w.Write([]string{
				strconv.Itoa(int(d)), strconv.Itoa(i), strconv.FormatUint(tries, 10),
				fmt.Sprintf("%.3f", ms),
			})
			w.Flush()
			if elapsed > 0 {
				rate += float64(tries) / elapsed.Seconds() / float64(len(levels)**runs)
			}
		}
		mean, std := meanStd(times)
		meanAttempts, _ := meanStdU(attempts)
		fmt.Printf("%-3d %-6d %-10.3f %-14.3f %-12.0f\n", d, *runs, mean, std, meanAttempts)
	}
	fmt.Printf("\nestimated hash rate: %.0f hashes/s\n", rate)
	fmt.Printf("CSV written to %s\n", *out)
}

func meanStd(xs []float64) (float64, float64) {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	mean := sum / float64(len(xs))
	sq := 0.0
	for _, x := range xs {
		sq += (x - mean) * (x - mean)
	}
	if len(xs) < 2 {
		return mean, 0
	}
	return mean, math.Sqrt(sq / float64(len(xs)-1))
}

func meanStdU(xs []uint64) (float64, float64) {
	fs := make([]float64, len(xs))
	for i, x := range xs {
		fs[i] = float64(x)
	}
	return meanStd(fs)
}
