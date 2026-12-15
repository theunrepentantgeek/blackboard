# Proposal

## Why

Several producers can contribute facts of the same type, but today's permanent type completion forces consumers to coordinate those producers themselves. The board should own that accounting and report ordered completion boundaries while allowing later producers and continued subscriptions.

## What Changes

- Add `board.Open[T]() Source[T]`, with typed `Post(T) error` and `Close()` operations on each source. A closed source cannot post again, but another source for the same type can open.
- Track open sources per exact type and board. Only closing the last open source records a completion boundary.
- Retain facts and completion boundaries in one ordered history. Existing and late subscriptions observe every boundary in order, even when sources reopen before a subscriber catches up.
- **BREAKING**: Remove `board.Complete[T]()` and permanent type sealing, including `ErrTypeComplete`.
- **BREAKING**: Keep subscriptions alive after `WhenComplete` runs; invoke it once per retained boundary rather than once per subscription. `Cancel()` remains the owner-controlled, terminal stop operation.
- Keep `board.Post[T](T) error` for contributions without producer-managed completion. Reject direct posting while any source for the same exact type is open; successful direct posts do not create boundaries.
- Preserve `Query` as a fact-only snapshot: boundaries are neither returned nor passed to predicates.

## Capabilities

### New Capabilities

None. Source lifetimes extend the existing state and subscription capabilities.

### Modified Capabilities

- `blackboard-state`: Replace permanent type sealing with independently closable sources, source accounting, explicit posting errors, and retained fact/boundary history.
- `blackboard-subscriptions`: Replay every boundary, notify completion without terminating, and preserve filtering, error recovery, and cancellation across repeated source lifetimes.

## Impact

- Public API: add `Source[T]` and `Open[T]`; remove board-level `Complete[T]` and `ErrTypeComplete`; revise `WhenComplete` semantics and posting errors without renaming `Cancel`.
- Implementation: change history and posting in `blackboard.go`, subscription dispatch in `subscription.go`, and completion option documentation in `options.go`; a focused source implementation file may hold handle operations.
- Tests: replace permanent-completion expectations in `completion_test.go`, update directly dependent tests using `Complete`, and extend query and subscription coverage for retained boundaries.
- Documentation: revise `README.md`, `doc.go`, and `example_test.go`, especially examples that permanently close output channels from `WhenComplete`.
- No new dependencies, persistence, eviction, producer discovery, or automatic subscription termination.
