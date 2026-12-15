# Design

## Context

See `proposal.md` for motivation and the two capability deltas for the behavioral contract.

Today, `blackboard.go` owns one `history[T]` per exact `reflect.Type`. Each history has a mutex, a `[]T`, a permanent `complete` flag, and a set of subscriptions. `Post` and `Complete` serialize on that mutex. `Query` snapshots entries under the mutex and filters outside it.

In `subscription.go`, each worker has an independent history cursor and a buffered wake signal. At the end of a completed history, it marks itself completed, unregisters, invokes `WhenComplete`, and exits. Cancellation, filtering, and error recovery already synchronize through the history mutex. This structure provides the ordering and independent dispatch needed here, but its terminal completion state must be removed.

Existing documentation and tests explicitly assume permanent type sealing and one-shot finalization. In particular, `example_test.go` closes output channels from `WhenComplete`, and completion tests rely on worker exit without cancellation. Those assumptions cannot survive this change.

## Goals / Non-Goals

**Goals:**

- Preserve the ordered fact and completion-boundary history without storing a boundary tag alongside every fact.
- Give source registration, accepted posting, and last-source closure one synchronization order per exact type.
- Preserve existing callback admission, cancellation, error recovery, shallow assignment, and query snapshot guarantees.
- Keep each source's lifetime independent while avoiding accounting errors through copied handles.

**Non-Goals:**

- No global epochs, named cohorts, source-specific subscriptions, automatic source discovery, or producer-count APIs.
- No automatic source closure on garbage collection and no automatic subscription termination.
- No completion result payloads, callback error return values for `WhenComplete`, or changes to functional option signatures.
- No compatibility alias for permanent board completion or subscription method named `Complete`.

## Decisions

### 1. Retain fact segments with implicit boundaries

Replace `history[T].entries []T` with `segments []segment[T]`, using a private slice type:

```go
type segment[T any] []T
```

Initialize each newly created exact-type history with one empty segment. Facts append to the final segment. To record a completion boundary, append a new empty segment under the history mutex; the former tail becomes closed and must never receive more facts.

The invariant is that every segment except the last is closed, and the last is the writable tail. A boundary exists precisely when a segment has a successor. Merely reaching the end of the tail never implies completion, regardless of the open-source count. Opening a source does not add a segment.

```text
segments:  [ [a, b], [], [c] ]
replay:      a, b, boundary, boundary, c, wait
```

Empty closed segments preserve empty producer lifetimes, including consecutive boundaries. The trailing segment can also be empty, but has no boundary until a successor is appended. Nil and zero values are ordinary facts because no fact value encodes completion.

Use the unexported name `segment[T]` to describe a stored portion of history and avoid confusion with Go's iterator function types `iter.Seq` and `iter.Seq2`. This introduces no public API type.

This replaces the initially proposed tagged fact-or-boundary entries. Tagged entries provide one cursor and contiguous event storage, but every fact pays for a tag and alignment padding, and every boundary reserves space for an unused `T`. Segments store facts as plain `T` values and avoid copying earlier segments when growing the writable tail. A separate boundary-offset index remains rejected because it requires coordinating and merging two ordered structures.

On a typical 64-bit target, each segment header occupies 24 bytes. Ignoring spare capacity and allocator rounding, `N` facts and `B` boundaries require approximately `N * sizeof(T) + 24 * (B + 1)` bytes rather than `(N + B) * sizeof(historyEntry[T])` for tagged entries. Segments generally favor longer runs of facts, while tiny facts and frequent boundaries can favor tagged storage. Multiple backing arrays and unused capacity stranded in closed segments are the principal memory trade-offs. Replay and query remain linear in facts plus boundaries; throughput differences depend on workload rather than an assumed benefit from removing a predictable tag branch.

### 2. Use shared source state with the history mutex

`board.Open[T]() Source[T]` obtains the existing exact-type history, increments an `openSources` count under its mutex, and returns a value handle containing a pointer to private source state. The state references its history and tracks whether this source has closed. Copying a handle shares that state.

All reads and writes of the source's closed state, the history's source count, and its segment headers and facts occur under the same history mutex. Avoid a second source mutex and the lock-order complexity it would introduce. The board mutex continues to protect only history lookup and creation.

`Source[T].Post(T) error` checks that handle's closed state and appends a fact to the writable tail under the history mutex. Closing another source does not affect its eligibility to post. Successful appends signal subscriptions using the existing buffered wake mechanism without executing user code.

`Source[T].Close()` closes its state once and decrements `openSources`. If the count becomes zero, it appends exactly one empty segment, thereby recording a boundary, and signals subscriptions in the same critical section. Repeated closure cannot decrement again, including if a fresh source has since opened. Opening does not append a segment or synthesize a boundary.

The following are proposed API defaults, chosen to follow the library's existing handle and error conventions rather than additional user requirements:

- `Source[T]` is a value handle with shared pointer-backed state, like `Subscription`.
- `Close()` is idempotent and has no result, like the existing terminal controls.
- `Post` on a closed source returns an error matching exported `ErrSourceClosed`.
- Direct posting while a source is open returns an error matching exported `ErrSourcesOpen`.
- Zero-value source operations panic synchronously, consistently with invalid boards and subscriptions.

These defaults are made explicit in the deltas so implementation and acceptance tests do not have to guess.

### 3. Preserve a linear order across lifecycle races

The history mutex establishes these outcomes:

| Concurrent operations | Outcome |
| --- | --- |
| A source posts while that source closes | Posting first retains its fact before any resulting boundary; closing first rejects the post with `ErrSourceClosed`. |
| A fresh source opens while the last existing source closes | Opening first keeps the count positive and records no boundary; closing first records a boundary before later facts from the fresh source. |
| Several different sources close | Only the transition from one remaining source to zero records a boundary. |
| Copies close the same source | Only the first close changes accounting. |
| A direct board post races with source opening or closure | It succeeds only when the count is zero at its position in that order; otherwise it returns `ErrSourcesOpen` without an append. |

With zero open sources, `board.Post[T]` remains legal before the first source lifetime and after any boundary. It adds a fact, not a boundary. There is no permanent type mode and no inferred initial completion from an empty source count.

This follows the requested active-source restriction rather than introducing a permanent prohibition on mixing direct and source-managed contributions.

### 4. Dispatch boundaries at nonterminal segment transitions

Keep the existing per-subscription worker, wake channel, and history mutex. Replace the single cursor with a segment index and a fact index within that segment, initially both zero. Remove the subscription's terminal `completed` state and the history's permanent `complete` flag.

At each dispatch iteration:

1. Check cancellation and any uncleared message callback error under the history mutex before claiming a fact or boundary.
2. If a fact remains in the current segment, claim it and advance the fact index. Retain the current filter and message callback admission rules, including the post-filter cancellation check.
3. Otherwise, if a successor segment exists, advance the segment index, reset the fact index to zero, and admit the optional completion callback in that same critical section. Release the lock, invoke the callback, and continue after it returns.
4. Otherwise, the cursor has reached the end of the writable tail. Wait using the existing wake mechanism, regardless of source count, without generating completion.

Advancing to the next segment before invoking the callback prevents replaying the same boundary. Empty closed segments each produce their own transition, while an empty tail produces none. Crossing a boundary with no completion callback still leaves the worker active. Only cancellation removes a normal live subscription from the history's subscription set and permits its worker to exit. Worker cleanup must not run at a boundary.

Read segment headers and cursor positions under the history mutex; do not retain pointers to headers across unlocks because appending facts or segments can replace backing arrays.

Completion callbacks run serially with that subscription's filters and message callbacks, outside library locks. A callback can query, post where permitted, subscribe, open or close sources, or cancel itself through safely published handles. Any history appended by reentrant operations is processed later in sequence.

The same retained sequence is replayed for every subscription:

```text
history:     fact a --> boundary --> fact b --> boundary
subscriber:  on(a)  --> done()   --> on(b)  --> done() --> wait
```

An uncleared error on `a` delays that subscription's boundary and `b`, even if more sources have opened and closed. `ClearError` resumes after the failed fact without skipping a pending boundary.

Cancellation remains distinct from completion: it synthesizes no boundary or notification and suppresses callbacks not yet admitted. A callback admitted before cancellation can finish. No `Subscription.Complete()` method is added.

### 5. Keep queries fact-only

Under the history mutex, concatenate the segments in order into an independent `[]T` snapshot. Empty segments contribute no candidates. Release the mutex before evaluating the required predicate. Reuse the current in-place result filtering and reference-clearing approach on that private snapshot.

Do not expose segment structure or synthesize values for implicit boundaries. Snapshot membership, append order, duplicates, nil values, shallow references, panic propagation, and independence from subscription progress remain unchanged. Querying does not consume boundaries or change source accounting.

### 6. Migrate completion consumers explicitly

Remove `Blackboard.Complete[T]` and `ErrTypeComplete` rather than leaving aliases with misleading semantics. Update examples and documentation to use sources for closure-managed facts and retain direct `Post` examples for facts without completion.

`WhenComplete` now means that a retained producer boundary has been reached, not that the subscription can never deliver again. Examples must not close a permanently reused output channel on every completion callback. A one-boundary example can notify through a safely buffered one-shot signal when its setup guarantees exactly one boundary, then explicitly cancel the subscription before returning; examples demonstrating multiple boundaries must consume repeatable notifications.

Tests using `testing/synctest` must explicitly cancel subscriptions that previously exited on completion. Preserve the existing admission-race tests with their expectations applied per boundary, rather than weakening them to timing-based checks.

## Risks / Trade-offs

- [A gap between producer registrations records an earlier boundary than the application intended] -> Document that completion covers registered producers. Producers intended to share one boundary must overlap their source lifetimes, for example by registering them before starting their work.
- [A leaked source prevents the next boundary] -> Document producer ownership and `defer source.Close()`; do not hide leaks with finalizers.
- [Subscriptions now live indefinitely after completion] -> Require explicit owner cancellation in documentation, examples, and tests; retain nonblocking cancellation and worker cleanup.
- [Historical completion callbacks repeat side effects during late replay] -> Document that every boundary is replayed, and demonstrate repeat-safe consumers rather than collapsing history.
- [Existing consumers close output channels on completion] -> Mark the semantic break prominently and remove unsafe examples. A boundary alone no longer guarantees there will be no later delivery.
- [Frequent short or empty lifetimes increase segment-header overhead and nonempty segments add backing-array allocations] -> Accept one segment per boundary plus the writable tail to preserve all replay semantics; do not claim a universal memory or CPU improvement.
- [Closed segments strand unused fact capacity that later contributions cannot reuse] -> Record this trade-off rather than introducing copying or compaction on closure; keep memory behavior simple and cause-scoped.
- [Exhausting the writable tail is mistaken for completion] -> Require a successor segment before admitting a boundary and cover empty tails, direct-post-only histories, and consecutive empty lifetimes in focused tests.
- [Crossing a boundary accidentally clears errors, unregisters a worker, or changes cancellation admission] -> Cover ordered recovery, reopening while blocked, and cancellation around completion callbacks with deterministic tests.

## Migration Plan

1. Introduce segmented history and source state, replacing permanent type sealing and flattening segment contents for query snapshots.
2. Convert subscription dispatch to use segment/fact cursors and consume implicit boundaries without exiting while preserving cancellation and error admission semantics.
3. Replace directly affected completion tests and migrate existing `Complete` call sites in tests and examples to explicit source ownership and subscription cancellation.
4. Update exported API documentation and README examples to describe the breaking contract and producer registration timing.
5. Run formatting, tests, race checks, and vet as listed in `tasks.md` before release.

There is no persisted state migration. Rollback requires reverting the cohesive API and dispatch change together and restoring dependent examples and tests; keeping only an old completion alias would not restore the former contract.
