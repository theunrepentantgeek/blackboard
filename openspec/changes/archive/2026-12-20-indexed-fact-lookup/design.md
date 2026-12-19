# Design

## Context

See the proposal for motivation and the index spec for the behavioral contract. Each exact-type history currently stores append-only fact segments separated by completion boundaries, protected by a history mutex. `Query` copies facts under that mutex and executes user predicates after releasing it; posts and source operations use the same history lock.

## Goals / Non-Goals

**Goals:**
- Incremental catch-up without executing key functions on the posting path.
- Consistent per-call snapshots and independent index ownership.

**Non-Goals:**
- Cross-type snapshots, producer-completion detection, index registration, or eviction.
- Deep-copying facts or detecting changes to keys in referenced data.

## Decisions

### A board method creates an independently owned index

`board.CreateIndex[T, K](keyFn)` returns `*Index[T, K]`. Each invocation creates a distinct index containing its synchronization, history reference, key function, cursor, and `map[K][]T`. Copies of the pointer refer to the same index; the index value itself must not be copied. The board does not reference the index, run a worker, or require cancellation. Releasing all pointers allows the index to be reclaimed; retaining a pointer retains the associated history.

This avoids subscription catch-up and shutdown protocols. A board registry could share indexes by name, but adds lifecycle and identity policy that consumers do not currently need.

### Capture and process only the unindexed suffix

Serialize operations on one index. Under the history mutex, capture and copy the facts after its cursor up to a fixed history position, accounting for segment boundaries. Release the history mutex before calling the key function, then append each fact to its key's slice and advance the cursor as that fact is successfully indexed. Return from the resulting map before releasing index synchronization. Posts during extraction remain outside that call's snapshot and are picked up by a later call.

Advance the cursor only after the corresponding map insertion succeeds, and release synchronization even on panic. This preserves already completed work and lets a recovered caller retry the failing fact without duplicates. Do not retain a reference to writable history slice storage after releasing the history mutex.

An always-fresh full `Query` and consumer grouping avoids a persistent index but repeats the scan. A subscription-backed view requires an additional freshness barrier to avoid false misses. Updating indexes during posts would run consumer-defined work on the posting path and couple posting to index lifetime.

### Return independent results and expose ambiguity without resolving it

`Lookup` copies the matching slice before returning it. `GetByKey` returns a value only when the matching slice contains exactly one entry; no match and multiple matches both return the zero value and false. Duplicate posts are separate entries even when their values are identical. This leaves domain-specific deduplication to consumers.

Key functions must produce stable keys for a fact and must not recursively query the same index while its catch-up is running. They run synchronously on the lookup goroutine outside the history lock. `K` follows Go map semantics: interface-valued keys must have comparable dynamic values, and non-reflexive keys such as NaN do not match themselves.

## Risks / Trade-offs

- [Additional memory and first-lookup latency] -> Keep the index optional, allocate on demand, and document that each independently created index retains its own view.
- [A throwaway index provides no opportunity to amortize its construction] -> Document a single lookup or get followed by discarding the index as an antipattern; prefer `Query` for one-off selection.
- [Slow key function delays other lookups on that handle] -> Serialize only per index, never hold the history lock while calling user code, and document the reentrancy restriction.
- [Changed keys yield stale results] -> Require key stability and caller synchronization of shared referenced data.
- [An empty result is mistaken for final absence] -> Document snapshot semantics and the separate need for producer or stage completion.
- [Many historical boundaries increase cursor complexity] -> Test empty and repeated lifetimes as well as facts before and after boundaries.

## Migration Plan

This is an additive API. Existing consumers can continue using `Query`; consumers choosing an index retain and share its pointer as needed. Removing an unused index requires only dropping its pointers.
