# Proposal

## Why

To read all retained facts of one type, callers currently have to pass an always-true predicate to `Query`. Give unfiltered reads a name so callers can express that intent directly.

## What Changes

- Add `board.All[F]()` to return a synchronous `[]F` snapshot of all retained facts of exact type `F` on that board. Preserve append order and duplicates, and omit source completion boundaries.
- Keep `Query` and its required-predicate behavior unchanged. Existing callers can adopt `All` without a migration.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-state`: Support unfiltered exact-type snapshots alongside filtered history queries.

## Impact

Adds one `Blackboard` method and focused tests, documentation, and an example. No changes to retained state, source or subscription behavior, indexes, or dependencies.
