# Proposal

## Why

`Cancel()` returns without waiting for admitted subscription work, so owners cannot use its return as a signal to release resources used by callbacks. Making it wait would deadlock callbacks that cancel their own subscription (see #16).

## What Changes

- Add the optional `AfterCancelation(func())` subscription option to notify owners once canceled processing has stopped.
- Keep `Cancel()` nonblocking and safe to call from a subscription callback. Let admitted work, including any resulting error handling, finish before notifying.
- Keep cancellation notification separate from `WhenComplete`, which observes source boundaries rather than subscription shutdown. Do not drain queued work on cancellation.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-subscriptions`: Add a one-shot notification for a canceled subscription whose processing has stopped.

## Impact

The subscription options API, worker shutdown, documentation, and focused subscription tests change. Existing callers need no changes, and no new dependencies are required.
