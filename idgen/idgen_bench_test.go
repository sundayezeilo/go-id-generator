package idgen_test

import (
	"math"
	"testing"

	"github.com/sundayezeilo/go-id-generator/idgen"
)

func BenchmarkGenerator_NextID(b *testing.B) {
	gen, err := idgen.New(idgen.WithEnd(math.MaxInt))
	if err != nil {
		b.Fatal(err)
	}
	defer gen.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := gen.NextID(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSequence_Range(b *testing.B) {
	seq, err := idgen.Sequence(idgen.WithEnd(math.MaxInt))
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	count := 0
	for range seq {
		count++
		if count == b.N {
			break
		}
	}
}
