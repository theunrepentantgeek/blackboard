# Proposal

## Why

Subscription callback failures currently always pause processing. Consumers that can handle an error immediately cannot continue without separately coordinating error recovery.

## What Changes

- Add an optional error handler that chooses whether a failed subscription pauses or continues.
- Preserve the existing pause-and-clear behavior when no handler is configured.
- Define error visibility, cancellation, completion, invalid results, and non-retry behavior.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-subscriptions`: Configure error handling and define how handled and paused failures affect subscription progress.

## Impact

The public subscription options and error-result API, subscription dispatch, documentation, and focused subscription tests change. Existing callers retain the default behavior. No new dependencies are expected.
