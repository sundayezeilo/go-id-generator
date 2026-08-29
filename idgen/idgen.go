// Package idgen generates sequential integer IDs. It offers two APIs over
// the same underlying sequence: Sequence, a push-style iter.Seq[int] for
// ranging with `for id := range seq`, and Generator, a stateful pull-style
// wrapper for callers that want to fetch one ID at a time. Both are safe
// for concurrent use; see their doc comments for the specifics.
package idgen

import (
	"errors"
	"fmt"
	"iter"
	"math"
	"sync"
)

// ErrExhausted is returned once a Generator has produced every ID in its
// configured range. It's intentionally generic: id generation is
// domain-agnostic, so it's up to the caller to decide what exhaustion means
// in their context (e.g. rotate a range, alert, or treat it as fatal).
var ErrExhausted = errors.New("idgen: sequence exhausted")

const defaultEnd = math.MaxInt

type config struct {
	start int
	step  int
	end   int
}

// Option configures a Generator or Sequence.
// Functional options are used instead of a plain struct so that an unset
// option simply never runs: there's no zero-value to confuse with "not
// set", meaning WithStart(0) is indistinguishable from omitting WithStart.
type Option func(*config)

// WithStart sets the exclusive lower bound: the first ID produced is
// start+step, not start itself. Defaults to 0 (so the first default ID is 1).
func WithStart(start int) Option { return func(c *config) { c.start = start } }

// WithStep sets the increment between IDs. Must be positive. Defaults to 1.
func WithStep(step int) Option { return func(c *config) { c.step = step } }

// WithEnd sets the inclusive upper bound on produced IDs: no produced ID
// will ever exceed this value (see Sequence). Defaults to math.MaxInt.
func WithEnd(end int) Option { return func(c *config) { c.end = end } }

func newConfig(opts ...Option) (config, error) {
	cfg := config{start: 0, step: 1, end: defaultEnd}
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.step <= 0 {
		return config{}, fmt.Errorf("idgen: step must be positive, got %d", cfg.step)
	}
	return cfg, nil
}

// Sequence returns a push-style iterator yielding start+step, start+2*step,
// ... up to and including end. Range over it with a plain
// `for id := range seq` loop.
//
// The returned iter.Seq is stateless: each `for range` over it starts a
// fresh run from start, and it holds no shared mutable state, so it's safe
// to range over the same Sequence value concurrently from multiple
// goroutines — each range gets its own independent walk through the
// sequence.
func Sequence(opts ...Option) (iter.Seq[int], error) {
	cfg, err := newConfig(opts...)
	if err != nil {
		return nil, err
	}

	return func(yield func(int) bool) {
		id := cfg.start
		for {
			// id+cfg.step would overflow int (wrapping negative and
			// defeating the id<=cfg.end check below) — stop instead of
			// producing a bogus wrapped value. cfg.step is guaranteed
			// positive by newConfig, so this comparison itself can't
			// overflow.
			if id > math.MaxInt-cfg.step {
				return
			}
			id += cfg.step
			if id > cfg.end {
				return
			}
			if !yield(id) {
				return
			}
		}
	}, nil
}

// Generator is a stateful, concurrency-safe pull-style wrapper around
// Sequence, for callers that want to fetch one ID at a time (e.g. one call
// per incoming request) rather than range over a Sequence directly. Its
// mutex serializes access to the underlying iter.Pull cursor, so a single
// *Generator can be shared freely across goroutines.
type Generator struct {
	mu   sync.Mutex
	next func() (int, bool)
	stop func()
}

// New builds a Generator.
//
// Call Close when done with it: iter.Pull runs the sequence on its own
// goroutine and parks it between calls, so that goroutine must be released
// explicitly rather than left for the garbage collector.
func New(opts ...Option) (*Generator, error) {
	seq, err := Sequence(opts...)
	if err != nil {
		return nil, err
	}
	next, stop := iter.Pull(seq)
	return &Generator{next: next, stop: stop}, nil
}

// NextID returns the next ID, or ErrExhausted once the configured range has
// been fully consumed.
func (g *Generator) NextID() (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	id, ok := g.next()
	if !ok {
		return 0, ErrExhausted
	}
	return id, nil
}

// Close releases the goroutine backing this Generator. Safe to call more
// than once.
func (g *Generator) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stop()
}
