package idgen_test

import (
	"math"
	"testing"

	"github.com/sundayezeilo/go-id-generator/idgen"
)

// FuzzSequence checks, across arbitrary (start, step, end) triples, that
// Sequence upholds its contract: reject non-positive step; otherwise never
// panic, never yield a value past end, always yield strictly increasing
// values, and always advance by exactly step between consecutive values
// (i.e. never silently wrap on overflow — see the overflow guard in
// Sequence). Iteration is capped per-run so a huge (start, end) span can't
// make a single fuzz input run forever.
//
// Run with: go test ./idgen/... -fuzz=FuzzSequence -fuzztime=30s
func FuzzSequence(f *testing.F) {
	f.Add(0, 1, 10)
	f.Add(-5, 3, 5)
	f.Add(0, 2, 5) // end not reachable exactly (boundary regression)
	f.Add(math.MaxInt-2, 1, math.MaxInt)
	f.Add(math.MinInt, 1, math.MinInt+5)
	f.Add(0, 0, 10)  // invalid step
	f.Add(0, -1, 10) // invalid step

	f.Fuzz(func(t *testing.T, start, step, end int) {
		seq, err := idgen.Sequence(idgen.WithStart(start), idgen.WithStep(step), idgen.WithEnd(end))
		if step <= 0 {
			if err == nil {
				t.Fatalf("step=%d should have been rejected", step)
			}
			return
		}
		if err != nil {
			t.Fatalf("unexpected error for start=%d step=%d end=%d: %v", start, step, end, err)
		}

		const maxCollect = 10_000
		prev := start
		count := 0
		for id := range seq {
			if id > end {
				t.Fatalf("id %d exceeds end %d (start=%d step=%d)", id, end, start, step)
			}
			if id <= prev {
				t.Fatalf("ids not strictly increasing: prev=%d id=%d (start=%d step=%d)", prev, id, start, step)
			}
			if id-prev != step {
				t.Fatalf("gap between consecutive ids is %d, want %d (start=%d step=%d)", id-prev, step, start, step)
			}
			prev = id
			count++
			if count >= maxCollect {
				break
			}
		}
	})
}
