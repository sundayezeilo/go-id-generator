package idgen_test

import (
	"sync"
	"testing"

	"github.com/sundayezeilo/go-id-generator/idgen"
)

// TestConcurrentNextID_NoDuplicatesNoRace hands out every ID in the range
// to a pool of goroutines and checks that each ID is produced exactly once.
// Run with -race in CI: Generator.NextID relies on iter.Pull's next/stop,
// which the standard library documents as unsafe to call concurrently
// without external synchronization — this is the test that would fail if
// Generator's mutex were ever removed.
func TestConcurrentNextID_NoDuplicatesNoRace(t *testing.T) {
	const (
		goroutines = 50
		perG       = 200
	)
	gen, err := idgen.New(idgen.WithEnd(goroutines * perG))
	if err != nil {
		t.Fatal(err)
	}
	defer gen.Close()

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		seen = make(map[int]bool, goroutines*perG)
		errs int
	)

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				id, err := gen.NextID()
				if err != nil {
					mu.Lock()
					errs++
					mu.Unlock()
					continue
				}
				mu.Lock()
				if seen[id] {
					t.Errorf("duplicate id %d", id)
				}
				seen[id] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if errs != 0 {
		t.Fatalf("unexpected exhaustion errors: %d", errs)
	}
	if len(seen) != goroutines*perG {
		t.Fatalf("want %d unique ids, got %d", goroutines*perG, len(seen))
	}
}

// TestConcurrentCloseAndNextID_NoPanicNoRace exercises the case where Close
// races with in-flight NextID calls. There's no single correct split of
// successes vs ErrExhausted here (that depends on scheduling) — the only
// contract is that it never panics and never races.
func TestConcurrentCloseAndNextID_NoPanicNoRace(t *testing.T) {
	gen, err := idgen.New(idgen.WithEnd(1000))
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_, _ = gen.NextID()
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		gen.Close()
	}()

	wg.Wait()
	gen.Close() // idempotent even after concurrent use
}
