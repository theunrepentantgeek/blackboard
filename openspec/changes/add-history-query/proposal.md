# Proposal

## Why

Participants can currently access retained knowledge only through asynchronous subscriptions, forcing them to maintain their own collections when they need to look things up. A synchronous predicate query makes the board's accumulated knowledge directly available without introducing another subscription or cursor.

## What Changes

- Add `(*Blackboard).Query[T any](predicate func(T) bool) []T` to search all retained entries of the exact type `T`.
- Capture a shallow copy of the candidates under the type's history lock, then evaluate the predicate outside library locks on the calling goroutine.
- Preserve append order and duplicates, exclude posts after the snapshot, and allow querying completed types.
- Return independently owned slice storage without changing retained history or subscription progress.
- Document synchronous validation, predicate panic propagation, and the limits of shallow snapshots.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-state`: Add synchronous, exact-type filtered history snapshots with concurrency and ownership guarantees; include querying in invalid-board validation.

## Impact

- Additive public API in `blackboard.go`, reusing the existing per-type histories and locks.
- Focused query tests alongside existing Go tests, including deterministic concurrency and reentrant predicate cases.
- Update package documentation, README reference, and examples.
- No new dependencies, storage format, identity rules, deduplication, or subscription API changes.
