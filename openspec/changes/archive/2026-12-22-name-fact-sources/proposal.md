# Proposal

## Why

Anonymous, last-source completion boundaries cannot identify which producers have finished. Consumers coordinating a known subset of producers must currently enforce overlapping source lifetimes or infer completion indirectly.

## What Changes

- **BREAKING** Require a unique name when opening each source for an exact fact type on a board; names remain reserved after closure.
- **BREAKING** Record and deliver a named completion for every source closure, rather than only when the last source closes.
- Provide a subscription helper that notifies once a consumer-selected set of source names has completed.
- **BREAKING** Reject direct posts to a fact type once any named source has been registered for it, even after all sources close.
- Preserve shared fact delivery, allow later uniquely named sources, and leave type freezing outside this change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-state`: Named source registration, per-source completion history, and direct-post admission.
- `blackboard-subscriptions`: Named completion callbacks and consumer-selected source completion milestones.

## Impact

Source opening, direct posting errors, completion callbacks, and existing tests and examples require migration. The implementation affects per-type history and subscription dispatch; no Gocus changes or new dependencies are included.
