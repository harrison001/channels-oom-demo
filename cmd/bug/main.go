// cmd/bug — reproduces the channel-OOM pattern described in
// https://harrisonsec.com/blog/channels-arent-message-passing/
//
// The bug: an outer loop spawns parsing goroutines without backpressure;
// each parsing goroutine tries to send into an unbuffered channel whose
// consumer is slow. Senders park on `sendq`. Each parked goroutine holds
// its stack + a reference to the Event it was about to send. Goroutine
// count and heap grow without bound.
//
// Run:  go run ./cmd/bug
// You will see goroutine count climb every second. Watch heap with:
//   go tool pprof -seconds 5 http://localhost:6060/debug/pprof/heap
//   curl -s http://localhost:6060/debug/pprof/goroutine?debug=1 | head -5
//
// Stop the process (Ctrl-C) before it actually OOMs your machine —
// this demo is intentionally bounded by a hard cap so you can observe
// the pattern without crashing your laptop.
package main

import (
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
	Payload string // simulate ~10KB per event
}

// process is intentionally slow — 3ms per event matches the blog's numbers.
func process(ev Event) {
	time.Sleep(3 * time.Millisecond)
	_ = ev
}

// parseEvent simulates upstream message parsing producing a ~10KB event.
func parseEvent(id int) Event {
	return Event{
		ID:      id,
		Payload: strings.Repeat("x", 10*1024),
	}
}

func main() {
	// Expose pprof on :6060 so the reader can capture profiles.
	go func() {
		log.Println("pprof listening on http://localhost:6060/debug/pprof/")
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	// THE BUG: unbuffered channel.
	events := make(chan Event)

	// Slow consumer.
	go func() {
		for ev := range events {
			process(ev)
		}
	}()

	// THE BUG: outer loop spawns producers without backpressure.
	// In production this was a Kafka consumer loop calling Poll() unconditionally.
	// Here we simulate the same shape: keep spawning parsers as fast as we can.
	go func() {
		for id := 0; ; id++ {
			// Each parser is a fresh goroutine that holds the Event in its stack
			// until rendezvous (which mostly never happens — consumer is too slow).
			go func(id int) {
				ev := parseEvent(id)
				events <- ev // blocks → parks on sendq → leaks goroutine + Event
			}(id)

			// Mimic 1K msg/sec ingestion (~1ms between spawns).
			time.Sleep(time.Millisecond)

			// HARD CAP so we don't actually OOM the user's laptop.
			// Comment this out at your own risk.
			if runtime.NumGoroutine() > 20000 {
				log.Println("hard cap reached — stopping spawns (real prod has no cap)")
				return
			}
		}
	}()

	// Report goroutine + heap every second.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	var memstats runtime.MemStats
	start := time.Now()
	for range tick.C {
		runtime.ReadMemStats(&memstats)
		fmt.Printf("t=%4.0fs  goroutines=%6d  heap_alloc=%6d MB\n",
			time.Since(start).Seconds(),
			runtime.NumGoroutine(),
			memstats.HeapAlloc/1024/1024,
		)
	}
}
