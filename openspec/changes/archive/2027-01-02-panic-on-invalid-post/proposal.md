# Proposal

## Why

Posting is an in-memory append; the two returned errors report misuse of the publishing API, not failure to store a valid fact or deliver it to a subscriber. Callers that choose a publishing style and manage their source lifetimes should be able to post without handling an error on every call.

## What Changes

- **BREAKING**: Remove the `error` result from `board.Post` and `source.Post`. A call that returns normally has appended its fact.
- A direct post after successful registration of any named source for the same board and exact fact type panics with `ErrSourcesOpen`, even if all sources have terminated. A post through a completed or canceled source panics with `ErrSourceClosed`. Both panics occur synchronously without appending.
- Preserve admission rules, ordering, and source outcomes. Recommend choosing direct posting or named sources for an application without adding application-wide enforcement. Leave `Open` errors and subscriber callback error handling unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-state`: Make both posting methods resultless and panic on the lifecycle violations they currently reject.

## Impact

Producers must replace `Post` error handling with statement calls and prevent lifecycle misuse before posting. The implementation affects the two methods, their Go call sites, tests, and package documentation. No storage or dependency changes.
