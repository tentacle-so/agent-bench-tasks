// Command ledgerd imports a JSON-lines account event stream into an in-memory ledger and prints the result.
//
//	ledgerd -in events.jsonl [-workers 4] [-autoscale] [-snapshot out.json] [-dead dead.tsv] [-metrics]
//	ledgerd -gen 100x500 > events.jsonl      # write a synthetic stream (accounts x events)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"example.com/ledgerd/internal/autoscale"
	"example.com/ledgerd/internal/dispatch"
	"example.com/ledgerd/internal/ingest"
	"example.com/ledgerd/internal/ledger"
	"example.com/ledgerd/internal/metrics"
)

func main() {
	in := flag.String("in", "-", "event stream (JSON lines), - for stdin")
	workers := flag.Int("workers", 4, "initial number of workers")
	queue := flag.Int("queue", 256, "per-worker queue capacity")
	auto := flag.Bool("autoscale", false, "size the pool from the backlog")
	minW := flag.Int("min", 1, "autoscale: minimum workers")
	maxW := flag.Int("max", 16, "autoscale: maximum workers")
	every := flag.Duration("every", 50*time.Millisecond, "autoscale: evaluation interval")
	overdraft := flag.Int64("overdraft", 0, "allowed overdraft (minor units)")
	snap := flag.String("snapshot", "", "write a JSON snapshot here")
	dead := flag.String("dead", "", "write dead letters (TSV) here")
	showMetrics := flag.Bool("metrics", false, "print metrics at the end")
	gen := flag.String("gen", "", "generate a stream ACCOUNTSxEVENTS to stdout and exit")
	flag.Parse()
	log.SetFlags(log.Ltime | log.Lmicroseconds)

	if *gen != "" {
		var a, e int
		if _, err := fmt.Sscanf(strings.Replace(*gen, "x", " ", 1), "%d %d", &a, &e); err != nil {
			log.Fatalf("-gen: want ACCOUNTSxEVENTS, got %q", *gen)
		}
		if _, err := ingest.Generate(os.Stdout, ingest.GenOptions{Accounts: a, Events: e, Seed: 1, Interleave: true}); err != nil {
			log.Fatal(err)
		}
		return
	}

	var r io.Reader = os.Stdin
	if *in != "-" {
		f, err := os.Open(*in)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		r = f
	}
	var deadW io.Writer
	if *dead != "" {
		f, err := os.Create(*dead)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		deadW = f
	}

	reg := metrics.NewRegistry()
	l := ledger.New(ledger.Options{Overdraft: *overdraft})
	pool := dispatch.New(dispatch.Options{Workers: *workers, QueueCap: *queue, OnPanic: func(k string, v any) {
		log.Printf("task for %s panicked: %v", k, v)
		reg.Counter("ledgerd_task_panics_total").Inc()
	}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var ctl *autoscale.Controller
	if *auto {
		p := autoscale.DefaultPolicy()
		p.Min, p.Max = *minW, *maxW
		var err error
		if ctl, err = autoscale.New(pool, p, nil); err != nil {
			log.Fatal(err)
		}
		go ctl.Run(ctx, *every, func(err error) bool { return errors.Is(err, dispatch.ErrClosed) }, func(err error) { log.Printf("autoscale: %v", err) })
	}

	start := time.Now()
	ing := &ingest.Ingester{Sub: pool, App: l, Dead: ingest.NewDeadLetters(deadW), Reg: reg}
	sum, err := ing.Run(r)
	if err != nil {
		log.Printf("ingest stopped: %v", err)
	}
	pool.Close()
	cancel()
	elapsed := time.Since(start)

	st := l.Stats()
	fmt.Printf("lines=%d submitted=%d malformed=%d applied=%d rejected=%d gaps=%d duplicates=%d in %s\n",
		sum.Lines, sum.Submitted, sum.Malformed, st.Applied, st.Rejected, st.Gaps, st.Duplicates, elapsed.Round(time.Millisecond))
	for cur, total := range l.Totals() {
		fmt.Printf("total %s %d\n", cur, total)
	}
	if ctl != nil {
		for _, d := range ctl.History() {
			fmt.Println("scale", d)
		}
	}
	if *snap != "" {
		f, err := os.Create(*snap)
		if err != nil {
			log.Fatal(err)
		}
		if err := l.WriteSnapshot(f, time.Now()); err != nil {
			log.Fatal(err)
		}
		f.Close()
	}
	if *showMetrics {
		reg.Gauge("ledgerd_workers").Set(int64(pool.Size()))
		reg.WriteText(os.Stdout)
	}
	if st.Gaps > 0 {
		os.Exit(3)
	}
}
