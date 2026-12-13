# Proposal

## Why

Participants need to know when no more knowledge of a type can arrive so they can finish processing and safely close their own output channels. Catching up with a still-open history does not provide that guarantee.

## What Changes

- Add idempotent, non-blocking `Complete[T]()` to permanently seal one exact type on one board, including a type with no posted entries.
- **BREAKING**: Change `Post[T](message T)` to return an error. Reject posts to a completed type without appending, with an error matching `ErrTypeComplete` through `errors.Is`.
- **BREAKING**: Replace `SubscribeWithFilter` with variadic `Subscribe(callback, options ...SubscriptionOption)`, `WithFilter(predicate)`, and `WhenComplete(func())`. Zero-option subscriptions remain valid.
- Drain each subscription independently after its type is sealed, invoke its optional completion callback once, and terminate its worker. Late subscribers still replay retained history before completing.
- Preserve error pauses: an uncleared callback error delays completion until `ClearError()`, including failure on the final entry.
- Keep cancellation distinct from completion: it suppresses a completion callback that has not already been admitted.
- Validate options synchronously before starting a worker. Filters remain typed at construction; a filter for the wrong subscription type is rejected during registration. Explicitly nil inputs are invalid, and the last option of each kind wins.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-state`: Typed posting returns errors; exact-type histories can be permanently completed without discarding retained knowledge.
- `blackboard-subscriptions`: Functional options replace the separate filtering method; subscriptions observe terminal completion after draining, subject to error and cancellation state.

These capability paths are established by the implemented, completed `add-blackboard-library` change, which has not yet been archived. There are currently no durable specs under `openspec/specs/`. This change builds on that baseline; archive the baseline before archiving this change. Capturing this proposal does not archive or edit the earlier change.

## Impact

- Changes `blackboard.go`, `subscription.go`, and adds functional-option definitions in `options.go`.
- Adds focused completion and option tests; updates existing filter call sites, examples, and API documentation.
- Callers using `SubscribeWithFilter` must migrate to `Subscribe(callback, WithFilter(predicate))`. Callers must handle `Post` rejection where correctness depends on acceptance.
- Retains the existing Go 1.27 generic-method API, per-type history, asynchronous serial workers, replay, and explicit error recovery.
- Adds no runtime dependencies, persistence, history eviction, board-wide completion, automatic completion propagation between types, or reopening/reset API.
