// cmd/fix — the fix: bounded channel + explicit producer-side backpressure.
//
// Same workload as cmd/bug, but:
//   1. events := make(chan Event, 256) — bounded ring buffer
//   2. producer uses `select { case events <- ev: ; case <-ctx.Done(): }` so
//      under sustained load the producer goroutine blocks (instead of
//      spawning unbounded helper goroutines that pile up on sendq).
//   3. NO outer loop spawning new goroutines per message — the producer is
//      a single long-lived goroutine that gets blocked when the channel is
//      full, propagating backpressure upstream.
//
// Run:  go run ./cmd/fix
// You should see goroutine count stay flat (~5-10) and heap stay flat.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"runtime"
	"strings"
	"time"
)

type Event struct {
	ID      int
	Payload string
}

func process(ev Event) {
	time.Sleep(3 * time.Millisecond)
	_ = ev
}

func parseEvent(id int) Event {
	return Event{
		ID:      id,
		Payload: strings.Repeat("x", 10*1024),
	}
}

func main() {
	go func() {
		log.Println("pprof listening on http://localhost:6060/debug/pprof/")
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	// THE FIX, part 1: bounded buffer.
	events := make(chan Event, 256)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Consumer (slow, same as bug).
	go func() {
		for ev := range events {
			process(ev)
		}
	}()

	// THE FIX, part 2: single producer goroutine with select-based
	// backpressure. When the channel is full, the producer blocks on send
	// instead of spawning fresh goroutines that pile up.
	go func() {
		for id := 0; ; id++ {
			ev := parseEvent(id)
			select {
			case events <- ev:
				// sent; loop continues
			case <-ctx.Done():
				return
			}
			// At sustained 1K/sec ingestion: this Sleep is only hit when
			// the channel has capacity. Once consumer falls behind, the
			// send above blocks and this loop runs at consumer-speed.
			time.Sleep(time.Millisecond)
		}
	}()

	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	var memstats runtime.MemStats
	start := time.Now()
	for range tick.C {
		runtime.ReadMemStats(&memstats)
		fmt.Printf("t=%4.0fs  goroutines=%6d  heap_alloc=%6d MB  chan_len=%4d\n",
			time.Since(start).Seconds(),
			runtime.NumGoroutine(),
			memstats.HeapAlloc/1024/1024,
			len(events),
		)
	}
}
