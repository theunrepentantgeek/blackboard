# Proposal

## Why

`Source.Close()` tells consumers only that a producer will post nothing more, but it always triggers `WhenComplete` and can satisfy `WhenAllSourcesComplete`. Producers need to distinguish success from an early exit so consumers don't treat incomplete work as successful.

## What Changes

- **BREAKING**: Replace `Source.Close()` with `Source.Complete()` for success and `Source.Cancel()` to end without declaring success. The first terminal call wins across all copies of the source handle.
- Keep `WhenComplete` for successful sources and add `WhenCancelled(func(string))` for canceled sources. Both outcomes are retained and replayed in order, including for empty sources.
- Keep `WhenAllSourcesComplete` success-only. A canceled watched source makes the milestone unreachable; callers can also configure `WhenCancelled` and match watched names.
- Preserve accepted facts and subscription lifetimes. Neither outcome rolls back facts, ends a subscription, or affects other sources.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-state`: Record one explicit terminal outcome per source while preserving fact history.
- `blackboard-subscriptions`: Deliver the matching source outcome and count only successes toward the completion milestone.

## Impact

Source owners must migrate `Close()` calls according to intent, typically using `defer source.Cancel()` for cleanup and `source.Complete()` on the success path. History scans used by snapshots and indexes must omit both kinds of boundary. No dependency or storage changes.
