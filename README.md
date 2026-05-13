# channels-oom-demo

Minimal runnable reproduction of the Go channel OOM pattern described in:
**[Channels Aren't Message Passing — Why I OOM-Killed the Same Pod Three Times](https://harrisonsec.com/blog/channels-arent-message-passing/)**

## What this shows

Two programs that run the same workload (1K/sec parsing, 3ms/event consumer) under different channel topologies:

| | `cmd/bug` | `cmd/fix` |
|---|---|---|
| Channel | `make(chan Event)` — unbuffered | `make(chan Event, 256)` — bounded |
| Producer | Outer loop spawning fresh goroutines per message | Single long-lived producer goroutine |
| Backpressure | None — senders pile up on `sendq` | `select` blocks producer when channel is full |
| Goroutine count after 30s | ~10,000+ (climbing) | ~5 (flat) |
| Heap after 30s | 100+ MB (climbing) | < 10 MB (flat) |
| Production outcome | OOM kill | Stable |

## Run it

```bash
# Bug — watch goroutines + heap climb every second
go run ./cmd/bug

# Fix — watch goroutines + heap stay flat
go run ./cmd/fix
```

Each program exposes pprof on `localhost:6060`. In another terminal:

```bash
curl -s 'http://localhost:6060/debug/pprof/goroutine?debug=1' | head -20
go tool pprof -text http://localhost:6060/debug/pprof/heap
```

## Why this matters

The bug isn't `make(chan T)` — unbuffered channels are fine if the producer is bounded. The bug is the **outer loop** spawning fresh goroutines per inbound message, where each helper goroutine parks on `sendq` holding ~10KB of event data plus its own stack.

The fix isn't "use buffered channels." It's **producer-side backpressure**: one long-lived producer goroutine that blocks on a full channel instead of spawning unbounded helpers.

See the blog post for the runtime mechanics (`hchan` struct, `chansend` four-path logic, why GC can't help).

## Safety

`cmd/bug` has a hard cap at 20,000 goroutines so it won't actually OOM your laptop. Remove the cap in `cmd/bug/main.go` if you want to see the kernel OOM-killer fire — but only on a machine you don't care about.

## License

MIT
