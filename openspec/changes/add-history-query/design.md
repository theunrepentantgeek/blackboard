# Design

## Context

See `proposal.md` for motivation and `specs/blackboard-state/spec.md` for the query contract.

`Blackboard` already owns exact-type histories containing append-only `[]T` entries, completion state, and subscription registrations. `history[T]()` briefly holds the board mutex to resolve or initialize a history; the history mutex protects its entries and lifecycle. Subscription predicates and callbacks already run outside these locks.

The test helper `retained[T]` in `blackboard_test.go` uses `slices.Clone` under the history mutex. Query can use the same snapshot mechanism in production without exposing internals or adding a storage abstraction. Existing tests use Gomega and `testing/synctest` for deterministic concurrency.

## Goals / Non-Goals

**Goals:**

- Bound lock ownership to candidate capture, never user predicate execution.
- Keep snapshot membership stable across concurrent or reentrant posts.
- Give callers independent slice storage while preserving existing value-assignment semantics.
- Reuse exact-type histories without coupling query execution to subscription workers.

**Non-Goals:**

- Latest-value resolution, entity identity, replacement, removal, or deduplication.
- Deep copying, cross-type atomic snapshots, or an atomic query-and-subscribe operation.
- Streaming queries, indexes, cancellation, parallel filtering, query options, or subscription refactoring.

## Decisions

### Public API and validation

Add `func (b *Blackboard) Query[T any](predicate func(T) bool) []T` beside the existing board methods. Check for a nil predicate synchronously, then use `history[T]()` for existing board validation and exact-type lookup. An absent history can be initialized by the existing helper; this does not complete the type or start a worker.

A required predicate follows `WithFilter`'s existing validation convention; nil does not mean "match all." An accepting predicate covers that case without additional APIs. As a minor planning choice, empty results guarantee only length zero: callers must not depend on nil versus non-nil slice identity.

### Capture candidates before executing user code

Resolve the history, acquire its mutex, clone `h.entries` with `slices.Clone`, and release the mutex before calling the predicate. The capture is the membership boundary. Preserve the captured order throughout filtering, and ignore completion state when reading retained entries.

```text
resolve exact-type history
          |
          v
lock history --> shallow clone entries --> unlock history
                                                |
                                                v
                                  serial predicate evaluation
                                                |
                                                v
                                  return accepted candidates
```

Alternatives considered:

- Filtering under the lock avoids a candidate copy but lets slow predicates block board operations and deadlocks on reentrant access. It contradicts the requested locking boundary.
- Capturing only a slice header can support read-only scans of an append-only prefix, but aliases board storage and makes subsequent in-place filtering unsafe. An owned copy has simpler ownership guarantees.
- Building a latest-state index changes append-only semantics and requires identity rules. The user explicitly chose all retained entries instead.

### Filter the owned snapshot in place

Compact accepted values into the private snapshot in append order and return the accepted prefix. Clear the unused tail so a retained result does not unnecessarily retain rejected referenced values. Do not recover predicate panics; no library locks are held during evaluation.

This avoids a second result buffer while preserving slice independence. It takes O(n) candidate copying and predicate evaluations, plus O(n) temporary element storage for n retained entries. Predicate cost remains caller-controlled. Completion, posting, and nested queries from a predicate use the normal public APIs without special handling.

### Preserve reference semantics and subscription independence

Copying a `T` is shallow, just as in `Post`. Replacing a returned slice element cannot affect retained entries, but mutations through pointers, maps, or nested slices can. Documentation must distinguish a stable candidate set from an immutable object graph and retain the existing caller-synchronization rule.

Query does not register subscriptions, signal workers, touch cursors, or wait for callbacks. A callback can query its own type, but there is no promise that its result excludes entries appended after that callback's message.

### Focus validation on the new contract

Add focused tests in `query_test.go`, reusing the existing Gomega and `testing/synctest` patterns. Use channel barriers, not sleeps, to hold a predicate after capture while a same-type post and completion finish; verify the new post is absent from the outer result but present in a later query.

Cover ordered duplicates, exact-type and board isolation, nil values, empty/no-match results, completed histories, result storage independence and shallow references, validation and panic propagation, nested queries, and queries from subscription callbacks. Include a focused concurrent workload for queries with posts, completion, and subscription controls under the race detector.

Once Query's own tests pass against known posted values, migrate the history assertions in the five posting tests in `blackboard_test.go` and `TestCompleteEmptyTypeAndRepeatedCalls` in `completion_test.go` to Query with an always-true predicate. Preserve their existing expectations, then remove `retained[T]` and the unused `slices` import from `blackboard_test.go`. This tests observable behavior without coupling those tests to history storage or locking.

Keep the private subscription-registration checks in `options_test.go` and `validation_test.go`: Query cannot reveal whether invalid registration left a subscription behind. Keep existing subscription replay tests unchanged as an independent observation path, and never derive Query's expected results from another query. No broader test refactoring is included.

## Risks / Trade-offs

- Large histories require O(n) copying while the type lock is held -> keep filtering outside locks; accept the requested snapshot cost without introducing indexes or benchmarks unrelated to this change.
- A narrow result can retain the candidate-sized allocation -> clear rejected references; defer alternative allocation strategies until measured demand justifies them.
- Shared referenced objects can change during filtering -> document shallow semantics and require caller synchronization; do not imply deep snapshot isolation.
- Independent concurrent queries can invoke the same caller-supplied predicate concurrently -> each call is serial internally, but shared predicate state remains the caller's responsibility.

## Migration Plan

This is an additive API with no data or dependency migration. Existing callers and subscriptions require no changes. Document the method in `doc.go`, the README feature/reference sections, and an executable example in `example_test.go`. Reverting the addition requires downstream callers to stop using Query but does not affect retained-state representation.
