# Proposal

## Why

Applications need a shared, typed repository of knowledge for a particular cause, with independent participants reacting as knowledge accumulates. This library implements the Blackboard design pattern: each board belongs to one investigation or unit of work, rather than acting as a reusable event bus.

## What Changes

- Introduce a Go 1.27 library with `NewBlackBoard() *Blackboard` and generic methods `Post[T]`, `Subscribe[T]`, and `SubscribeWithFilter[T]`.
- Retain all posted messages in memory for the lifetime of their board so late subscribers receive existing knowledge as well as future additions.
- Dispatch asynchronously through independent subscriptions, serially within each subscription, with optional filtering.
- Expose subscription errors and explicit recovery that continues after, rather than retries, the failed message.
- Provide terminal, non-blocking cancellation; an active callback may finish, but no further delivery starts.
- Document cause-scoped ownership, concurrency guarantees, invalid zero values, and unbounded in-memory retention.

## Capabilities

### New Capabilities

- `blackboard-state`: Creation, typed posting, cause isolation, and retention of accumulated application state.
- `blackboard-subscriptions`: Typed historical and live delivery, filtering, serial dispatch, error recovery, and cancellation.

### Modified Capabilities

None. The project has no existing specifications.

## Impact

- The repository currently contains a license, `braindump.md`, and OpenSpec scaffolding; no Go module, implementation, tests, or public API exist.
- Introduces the module `github.com/theunrepentantgeek/blackboard`, targeting Go 1.27 for generic methods. No third-party runtime dependencies are anticipated.
- Adds public `Blackboard` and `Subscription` types and their documented APIs.
- All state remains in-process. Persistence, eviction, bounded retention, board reuse/reset, distributed delivery, automatic retries, and event-bus features are out of scope.
- Applications must cancel subscriptions when their cause ends so dispatch goroutines do not retain boards indefinitely.
