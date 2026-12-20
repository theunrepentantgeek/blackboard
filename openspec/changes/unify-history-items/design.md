# Design

## Context

See `proposal.md` for motivation. `history[T]` currently retains `[]segment[T]`, initially containing one empty segment. `Source.Close` appends another empty segment when the last source closes. Subscription workers infer a completion boundary when advancing from one segment to the next; indexes maintain the same two-dimensional cursor and snapshot unindexed chunks. Queries concatenate the fact segments.

The existing state, subscription, and index specs already define the required observable behavior. This design changes representation only, so delta specs are skipped.

## Goals / Non-Goals

**Goals:**

- Give facts and controls explicit identities in one append order.
- Make each consumer's progress a single next-item position.
- Preserve callback admission, error disposition, snapshot membership, and successful index progress across panics.

**Non-Goals:**

- Export the item model or let callers post arbitrary control items.
- Add control kinds beyond fact and completion, or define a generic control callback.
- Change source lifetimes, locking, wakeup mechanisms, retention, or public signatures.
- Introduce interning, numeric encoding, or a new dependency.

## Decisions

### 1. Use private, explicitly tagged items

Keep the representation private, matching the existing private history:

```go
type itemKind string

const (
    itemKindFact       itemKind = "Fact"
    itemKindCompletion itemKind = "Completion"
)

type item[T any] struct {
    kind itemKind
    fact T
}
```

`history[T]` holds `items []item[T]`, initially empty. Every append explicitly supplies its kind. The fact field is meaningful only for `Fact`; completion items leave it at the zero value. Nil and zero-valued facts remain ordinary fact items.

Consumers distinguish the two kinds explicitly. An empty or unknown kind indicates an internal programming error and must panic with the offending kind rather than silently treating it as a fact, completion, or ignorable future control. Any invariant check performed under a lock must leave the lock released on panic.

An empty string as the fact tag was rejected because it gives facts special treatment and conceals missing initialization. A numeric enum was rejected in favor of directly inspectable string values. String literals do not require per-item copies of their bytes in the standard Go implementation, but each item still carries a string header. `unique.Handle` adds machinery and indirection without useful byte deduplication for these constants.

### 2. Keep append ordering and source accounting unchanged

Use one history append path accepting an item, requiring the history mutex and signaling subscriptions after append. Both direct and source posting append `Fact` items after their existing validation. The last-source transition appends exactly one `Completion` item through the same path.

Opening a source appends nothing. Repeated closure, non-final closure, rejected posts, and an initially idle history append nothing. Consecutive empty lifetimes produce adjacent completion items, not collapsed boundaries.

```text
Before: [[a, b], [], [c], []]
After:  [Fact(a), Fact(b), Completion, Completion, Fact(c), Completion]
```

Retain the history mutex as the single ordering point for source operations, append, and subscription admission. Do not split the last-source transition from its completion append.

### 3. Dispatch subscriptions using a next-item cursor

Replace `segmentIndex` and `factIndex` with `itemIndex`, the next unconsumed item. Under the history mutex, check cancellation and stored failure before considering the next item. If the cursor equals the current length, wait using the existing buffered wake channel; reaching the tail never implies completion.

Copy and consume one item under the mutex, then dispatch outside it. A completion item invokes the optional `WhenComplete` callback and continues; absence of that callback still consumes the item. A fact item follows the existing filtering, callback, and error-handler path.

Preserve admission semantics: cancellation checked under the mutex controls admission, and an admitted unfiltered fact or completion callback may finish after cancellation. For a filtered fact, keep the post-filter cancellation check before admitting its callback. Advance the cursor before user processing so rejected and failed facts are not retried; stored errors block all later items until cleared. Keep `AfterCancelation` after admitted work and error disposition finish, and preserve normal propagation of user panics.

Do not introduce a batch dispatch path: it would complicate cancellation admission and serial boundary handling without being needed for this refactor.

### 4. Query a fact-only snapshot

Under the history mutex, traverse items in order and copy only `Fact` payloads into independent candidate storage. Explicitly exclude `Completion` items before predicate execution. Release the mutex before running the predicate, preserving the existing result compaction and clearing behavior.

Do not pass zero payloads from completion items to predicates. Preserve fixed snapshot membership, shallow value semantics, duplicates, and length-zero results. Copying the entire tagged history before extracting facts was rejected because queries need only fact payloads.

### 5. Catch up indexes from a copied item suffix

Replace the index's cursor pair with `itemIndex` and remove `indexChunk[T]`. With the index mutex held, copy the unindexed item suffix under the history mutex, then release the history mutex before processing it. This fixes snapshot membership and avoids traversing a slice that concurrent append may reallocate.

For each completion item, advance the cursor without invoking the key function. For each fact, extract its key and insert into the entries map, then advance the cursor. If extraction or map insertion panics, the cursor remains on the failed fact; earlier successful insertions and consumed controls remain committed. A later lookup retries that fact without duplicating earlier entries and may capture newer history.

Advancing directly to the captured end before processing was rejected because it would lose unindexed facts on panic. Keep index serialization and the existing prohibition on reentrant lookups through the same index.

## Risks / Trade-offs

- **Per-fact overhead:** A string header is typically 16 bytes on 64-bit Go, plus possible struct padding; completion items also reserve space for `T`. Accept this inspectability trade-off without claiming a memory reduction. Large-history optimization is separate work.
- **Admission regressions:** Moving dispatch logic can accidentally suppress admitted callbacks or admit work after cancellation. Preserve the existing lock boundaries and use the current cancellation, error-handler, and completion tests.
- **Index retry regressions:** Controls in the suffix must not disturb the failed fact's position. Extend panic-recovery coverage with interleaved completion items.
- **Fact/control confusion:** Completion payloads have the same zero value as valid facts. Explicit kinds, with focused zero/nil fact coverage around boundaries, prevent payload-based discrimination.
- **Lost wakeups or inferred completion:** Keep the existing signaling and waiting scheme; existing idle-tail and replay tests cover both behavior and consecutive empty lifetimes.

## Migration Plan

Make the storage, append, and consumer changes together so no path interprets the old representation. There is no persisted history to migrate and no client API migration.

Use the existing completion, source, subscription, query, and index suites as the behavioral baseline, adding only missing refactor-specific cases. Format touched Go files, run targeted tests, then the package suite with the race detector and `go vet`. Rollback restores the previous internal representation; no data conversion or configuration rollback is needed.
