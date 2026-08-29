# go-id-generator

A small, dependency-free Go package for generating sequential integer IDs,
built around Go's `iter` package (range-over-func, Go 1.23+). It offers two
APIs over the same underlying sequence:

- **`Sequence`** — a push-style `iter.Seq[int]` you range over directly.
- **`Generator`** — a stateful, concurrency-safe wrapper for callers that
  want to pull one ID at a time (e.g. one call per incoming request).

Both are safe for concurrent use. See [Concurrency](#concurrency--thread-safety)
below for the specifics and [Design notes & tradeoffs](#design-notes--tradeoffs)
for why the API looks the way it does.

## Install

```
go get github.com/sundayezeilo/go-id-generator
```

Requires Go 1.23+ (for `iter.Seq` / `iter.Pull`).

## Usage

### Push style: range over a `Sequence`

```go
seq, err := idgen.Sequence(idgen.WithStart(0), idgen.WithEnd(10), idgen.WithStep(2))
if err != nil {
    log.Fatal(err)
}
for id := range seq {
    fmt.Println(id) // 2, 4, 6, 8, 10
}
```

### Pull style: fetch one ID at a time from a `Generator`

```go
gen, err := idgen.New(idgen.WithEnd(3))
if err != nil {
    log.Fatal(err)
}
defer gen.Close()

for {
    id, err := gen.NextID()
    if errors.Is(err, idgen.ErrExhausted) {
        break
    }
    fmt.Println(id) // 1, 2, 3
}
```

See [`example/main.go`](example/main.go) for a runnable version of both.

## API

| Symbol | What it does |
|---|---|
| `Sequence(opts ...Option) (iter.Seq[int], error)` | Returns a push-style iterator over the configured range. |
| `New(opts ...Option) (*Generator, error)` | Builds a pull-style `Generator` over the configured range. |
| `(*Generator) NextID() (int, error)` | Returns the next ID, or `ErrExhausted` once the range is consumed. |
| `(*Generator) Close()` | Releases the goroutine backing the generator. Idempotent. |
| `WithStart(int)` | Exclusive lower bound. First ID is `start+step`, not `start`. Default `0`. |
| `WithStep(int)` | Increment between IDs. Must be positive. Default `1`. |
| `WithEnd(int)` | Inclusive upper bound. No ID ever exceeds this. Default `math.MaxInt`. |
| `ErrExhausted` | Sentinel returned once a `Generator`'s range is fully consumed. |

Full godoc: `go doc github.com/sundayezeilo/go-id-generator/idgen`.

## Concurrency & thread safety

- **`Sequence`** returns a *stateless* `iter.Seq[int]`: each `for range`
  over it starts a fresh walk from `start`, and the closure holds no shared
  mutable state. It's safe to range over the same `Sequence` value
  concurrently from multiple goroutines — each range is independent and
  none of them observe or affect each other.
- **`Generator`** is stateful (it holds a cursor via `iter.Pull`), so a
  `sync.Mutex` serializes every `NextID`/`Close` call. A single `*Generator`
  can be shared freely across goroutines: IDs are handed out exactly once
  each, with no duplicates and no races (see
  `idgen_concurrency_test.go`, run with `-race`).
- The mutex means concurrent callers of a shared `Generator` serialize on
  `NextID` — for an ID generator this is normally not a bottleneck (the
  critical section is just a channel handshake inside `iter.Pull`), but if
  you need higher throughput than a single mutex allows, either shard IDs
  across multiple `Generator`s (e.g. one per worker, using disjoint
  `WithStart`/`WithEnd`/`WithStep` ranges) or use `Sequence` directly and
  manage your own cursor per goroutine.

## Design notes & tradeoffs

- **Functional options over a plain struct.** `Option` avoids zero-value
  ambiguity: an option that's never called never touches the underlying
  field, so `WithStart(0)` is indistinguishable from omitting `WithStart`.
  A plain `struct{ Start int }` with a `Start == 0` fallback would
  conflate "explicitly zero" with "unset."
- **`start` is an exclusive bound.** The first ID produced is `start+step`,
  not `start` — this is why the zero-value default (`start=0, step=1`)
  produces `1` as the first ID rather than `0`. It's a deliberate,
  documented tradeoff (not "IDs start at 0 like an index"), chosen because
  most ID consumers (user-facing sequence numbers, row IDs, ticket numbers)
  expect the sequence to start at 1.
- **`end` is inclusive, enforced exactly.** `Sequence` checks the candidate
  ID against `end` *before* yielding it, so no produced ID ever exceeds
  `end` — even when `end` isn't an exact multiple of `step` away from
  `start` (e.g. `start=0, step=2, end=5` yields `2, 4`, not `2, 4, 6`).
- **Overflow near `math.MaxInt` stops instead of wrapping.** Since `step`
  is guaranteed positive, `id + step` could in principle overflow `int` and
  wrap to a negative number, which would defeat the `id <= end` check and
  silently produce garbage. `Sequence` checks for that before adding and
  stops the sequence instead.
- **`ErrExhausted` is a single generic sentinel**, not a domain-specific
  error — id generation itself is domain-agnostic, so what "exhausted"
  should mean (rotate the range? alert? treat as fatal?) is left to the
  caller via `errors.Is`.
- **Why `Generator` needs `Close()`.** `iter.Pull` runs the underlying
  `iter.Seq` on its own goroutine and parks it between calls so it can be
  resumed on demand. That goroutine is only released when `stop()` (wrapped
  here as `Close`) is called — there's no finalizer, so a `Generator` that's
  never closed leaks a goroutine for as long as the process runs. Always
  `defer gen.Close()` after a successful `New`.
- **`step <= 0` is rejected at construction**, by both `Sequence` and
  `New`, rather than left to produce an infinite (`step == 0`) or
  degenerate (`step < 0`) sequence at iteration time.

## Testing

```
go test ./...                              # unit + concurrency tests
go test -race ./...                        # same, with the race detector
go test -bench=. ./idgen/...               # benchmarks
go test ./idgen/... -fuzz=FuzzSequence -fuzztime=30s   # fuzzing
```

`idgen_fuzz_test.go` fuzzes `Sequence` across arbitrary `(start, step, end)`
triples and checks the contract holds: invalid `step` is always rejected;
otherwise no panic, no value past `end`, strictly increasing output, and a
constant gap of exactly `step` between consecutive values.

## License

[MIT](LICENSE)
