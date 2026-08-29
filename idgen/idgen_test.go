package idgen_test

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/sundayezeilo/go-id-generator/idgen"
)

func TestDefaults_FirstIDIsOne(t *testing.T) {
	gen, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	defer gen.Close()

	id, err := gen.NextID()
	if err != nil {
		t.Fatal(err)
	}
	if id != 1 {
		t.Errorf("want 1, got %d", id)
	}
}

func TestNoSharedState(t *testing.T) {
	opts := []idgen.Option{idgen.WithStart(0), idgen.WithEnd(10), idgen.WithStep(2)}

	g1, err := idgen.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer g1.Close()

	g2, err := idgen.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer g2.Close()

	id1, _ := g1.NextID()
	id2, _ := g2.NextID()
	if id1 != id2 {
		t.Errorf("independent generators with identical config diverged: %d != %d", id1, id2)
	}
}

func TestNew_PropagatesSequenceConfigError(t *testing.T) {
	if _, err := idgen.New(idgen.WithStep(0)); err == nil {
		t.Fatal("want error for step=0, got nil")
	}
	if _, err := idgen.New(idgen.WithStep(-1)); err == nil {
		t.Fatal("want error for negative step, got nil")
	}
}

// TestExplicitZeroStartNotDiscarded guards against a common footgun in
// options/config patterns that fall back to a default whenever a field
// looks "unset": an explicitly-passed zero value must not be silently
// replaced by the default. WithStart(0) must behave identically to
// omitting WithStart.
func TestExplicitZeroStartNotDiscarded(t *testing.T) {
	explicit, err := idgen.New(idgen.WithStart(0), idgen.WithEnd(5))
	if err != nil {
		t.Fatal(err)
	}
	defer explicit.Close()

	implicit, err := idgen.New(idgen.WithEnd(5))
	if err != nil {
		t.Fatal(err)
	}
	defer implicit.Close()

	for i := range 5 {
		a, errA := explicit.NextID()
		b, errB := implicit.NextID()
		if a != b {
			t.Fatalf("iteration %d: WithStart(0)=%d, default=%d (should match)", i, a, b)
		}
		if (errA == nil) != (errB == nil) {
			t.Fatalf("iteration %d: error mismatch: %v vs %v", i, errA, errB)
		}
	}
}

// TestSequence_TableDriven exercises Sequence across the boundary cases a
// public API needs to hold up against: empty ranges, single-element ranges,
// negative bounds, an overshooting step, invalid step, and the int-overflow
// cases idgen.go guards against explicitly (see the comment above the
// overflow check in Sequence).
func TestSequence_TableDriven(t *testing.T) {
	tests := []struct {
		name    string
		opts    []idgen.Option
		want    []int
		wantErr bool
		limit   int // cap collected values for effectively-unbounded ranges; 0 = no cap
	}{
		{
			name:  "defaults (start 0, step 1, end MaxInt)",
			limit: 3,
			want:  []int{1, 2, 3},
		},
		{
			name: "custom start/step/end",
			opts: []idgen.Option{idgen.WithStart(0), idgen.WithStep(2), idgen.WithEnd(10)},
			want: []int{2, 4, 6, 8, 10},
		},
		{
			name: "nonzero start",
			opts: []idgen.Option{idgen.WithStart(5), idgen.WithStep(1), idgen.WithEnd(8)},
			want: []int{6, 7, 8},
		},
		{
			name: "end below first candidate yields nothing",
			opts: []idgen.Option{idgen.WithStart(0), idgen.WithStep(5), idgen.WithEnd(3)},
			want: nil,
		},
		{
			name: "start equal to end yields nothing (start is exclusive)",
			opts: []idgen.Option{idgen.WithStart(5), idgen.WithStep(1), idgen.WithEnd(5)},
			want: nil,
		},
		{
			name: "single element range",
			opts: []idgen.Option{idgen.WithStart(0), idgen.WithStep(1), idgen.WithEnd(1)},
			want: []int{1},
		},
		{
			name: "negative start and end",
			opts: []idgen.Option{idgen.WithStart(-10), idgen.WithStep(5), idgen.WithEnd(0)},
			want: []int{-5, 0},
		},
		{
			name: "entirely negative range",
			opts: []idgen.Option{idgen.WithStart(-10), idgen.WithStep(1), idgen.WithEnd(-5)},
			want: []int{-9, -8, -7, -6, -5},
		},
		{
			name: "step larger than range yields nothing",
			opts: []idgen.Option{idgen.WithStart(0), idgen.WithStep(100), idgen.WithEnd(5)},
			want: nil,
		},
		{
			name:    "zero step rejected",
			opts:    []idgen.Option{idgen.WithStep(0)},
			wantErr: true,
		},
		{
			name:    "negative step rejected",
			opts:    []idgen.Option{idgen.WithStep(-3)},
			wantErr: true,
		},
		{
			// end (5) must never be exceeded, so this must stop at 4, not
			// 6 (the natural off-by-one an inclusive-end loop can fall into
			// if it checks the bound before adding step).
			name: "never yields past end",
			opts: []idgen.Option{idgen.WithStart(0), idgen.WithStep(2), idgen.WithEnd(5)},
			want: []int{2, 4},
		},
		{
			name: "overflow near MaxInt stops instead of wrapping negative",
			opts: []idgen.Option{idgen.WithStart(math.MaxInt - 3), idgen.WithStep(2), idgen.WithEnd(math.MaxInt)},
			want: []int{math.MaxInt - 1},
		},
		{
			name: "start already at MaxInt yields nothing",
			opts: []idgen.Option{idgen.WithStart(math.MaxInt), idgen.WithStep(1), idgen.WithEnd(math.MaxInt)},
			want: nil,
		},
		{
			name: "start one below MaxInt yields exactly MaxInt",
			opts: []idgen.Option{idgen.WithStart(math.MaxInt - 1), idgen.WithStep(1), idgen.WithEnd(math.MaxInt)},
			want: []int{math.MaxInt},
		},
		{
			name: "very negative start near MinInt does not need the overflow guard",
			opts: []idgen.Option{idgen.WithStart(math.MinInt), idgen.WithStep(1), idgen.WithEnd(math.MinInt + 2)},
			want: []int{math.MinInt + 1, math.MinInt + 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seq, err := idgen.Sequence(tt.opts...)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			var got []int
			for id := range seq {
				got = append(got, id)
				if tt.limit > 0 && len(got) == tt.limit {
					break
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSequence_RangingTwiceReplaysFromStart pins down that an iter.Seq value
// holds no cursor of its own. Ranging over the same Sequence twice must
// replay it from the beginning both times, not resume or come up empty the
// second time.
func TestSequence_RangingTwiceReplaysFromStart(t *testing.T) {
	seq, err := idgen.Sequence(idgen.WithEnd(6), idgen.WithStep(2))
	if err != nil {
		t.Fatal(err)
	}

	collect := func() []int {
		var got []int
		for id := range seq {
			got = append(got, id)
		}
		return got
	}

	first := collect()
	second := collect()
	if !reflect.DeepEqual(first, second) || len(first) == 0 {
		t.Fatalf("ranging the same Sequence twice should replay identically: %v vs %v", first, second)
	}
}

func TestSequence_EarlyBreakStopsIteration(t *testing.T) {
	seq, err := idgen.Sequence(idgen.WithEnd(6), idgen.WithStep(2))
	if err != nil {
		t.Fatal(err)
	}

	var got []int
	for id := range seq {
		got = append(got, id)
		if len(got) == 2 {
			break // exercises the yield-returns-false path
		}
	}

	want := []int{2, 4}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestExhaustion_NeverExceedsEnd checks both that exhaustion is reported
// correctly once the range is consumed, and that no yielded ID ever
// exceeds the configured end.
func TestExhaustion_NeverExceedsEnd(t *testing.T) {
	gen, err := idgen.New(idgen.WithStart(0), idgen.WithEnd(5), idgen.WithStep(2))
	if err != nil {
		t.Fatal(err)
	}
	defer gen.Close()

	id1, err := gen.NextID()
	if err != nil || id1 != 2 {
		t.Fatalf("want 2, nil; got %d, %v", id1, err)
	}

	id2, err := gen.NextID()
	if err != nil || id2 != 4 {
		t.Fatalf("want 4, nil; got %d, %v", id2, err)
	}

	if _, err := gen.NextID(); !errors.Is(err, idgen.ErrExhausted) {
		t.Fatalf("want ErrExhausted (id 6 would exceed end of 5), got %v", err)
	}
}

func TestNextID_AfterExhaustion_KeepsReturningErrExhausted(t *testing.T) {
	gen, err := idgen.New(idgen.WithEnd(1))
	if err != nil {
		t.Fatal(err)
	}
	defer gen.Close()

	if _, err := gen.NextID(); err != nil {
		t.Fatalf("first NextID: got %v, want nil", err)
	}
	for i := range 3 {
		if _, err := gen.NextID(); !errors.Is(err, idgen.ErrExhausted) {
			t.Fatalf("call %d after exhaustion: got %v, want ErrExhausted", i, err)
		}
	}
}

func TestClose_Idempotent(t *testing.T) {
	gen, err := idgen.New(idgen.WithEnd(5))
	if err != nil {
		t.Fatal(err)
	}
	gen.Close()
	gen.Close() // must not panic
}

func TestNextID_AfterClose_ReturnsExhausted(t *testing.T) {
	gen, err := idgen.New(idgen.WithEnd(5))
	if err != nil {
		t.Fatal(err)
	}
	gen.Close()

	if _, err := gen.NextID(); !errors.Is(err, idgen.ErrExhausted) {
		t.Fatalf("want ErrExhausted after Close, got %v", err)
	}
}
