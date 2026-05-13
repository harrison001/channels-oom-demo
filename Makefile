.PHONY: bug fix pprof-bug pprof-fix clean

bug:
	go run ./cmd/bug

fix:
	go run ./cmd/fix

# Capture goroutine + heap profile from the running bug demo.
# Run `make bug` in one terminal, then `make pprof-bug` in another.
pprof-bug:
	@echo "--- goroutine summary (top 5) ---"
	@curl -s 'http://localhost:6060/debug/pprof/goroutine?debug=1' | head -20
	@echo "--- heap summary ---"
	@curl -s 'http://localhost:6060/debug/pprof/heap?debug=1' | head -10

pprof-fix:
	@echo "--- goroutine summary (top 5) ---"
	@curl -s 'http://localhost:6060/debug/pprof/goroutine?debug=1' | head -20
	@echo "--- heap summary ---"
	@curl -s 'http://localhost:6060/debug/pprof/heap?debug=1' | head -10

clean:
	rm -f cpu.prof heap.prof goroutine.prof
