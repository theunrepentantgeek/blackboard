# Proposal

## Why

Consumers joining retained facts by identity currently repeat whole-history queries or build and maintain their own indexes. An optional derived index can make repeated lookups simpler while keeping the board's retained facts authoritative.

## What Changes

- Add a typed, pointer-owned index created by `board.CreateIndex[T, K](keyFn)`, with comparable keys that remain stable for each posted fact.
- Provide `Lookup` for all matching facts and `GetByKey` for exactly one match, preserving retained duplicates and ordering.
- Catch up incrementally when an index is queried, without a background subscription or changes to posting and source lifecycles.
- Define snapshot, concurrency, memory, and shallow-copy behavior, and document the distinction between an index miss and producer completion.
- Leave `Query` unchanged; cross-type snapshots and batch queries are outside this change.

## Capabilities

### New Capabilities

- `blackboard-indexes`: Incremental, keyed views of a board's retained exact-type facts.

### Modified Capabilities

None.

## Impact

Adds a public generic index API and index-specific tests and documentation. The index references the board's retained history and uses additional memory, but does not become an independent source of truth or change existing query and subscription behavior. Motivated by #13; #12's cross-type snapshot question remains separate.
