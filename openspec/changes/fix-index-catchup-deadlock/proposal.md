# Proposal

## Why

Index catch-up invokes user key functions while holding the index mutex, so two indexes that consult each other can deadlock during concurrent lookups. This also contradicts the documented promise that key extraction runs outside library locks.

## What Changes

- Run key functions without holding library locks or introducing an equivalent wait for another index's extraction.
- Preserve fixed lookup snapshots, append-order results, shared incremental catch-up, and panic recovery without re-indexing committed facts.
- **BREAKING**: Concurrent lookups may invoke the same index's key function concurrently and may extract an in-flight fact more than once. Callers must synchronize shared callback state and tolerate repeated invocation.
- Document that key-function lookup dependencies must terminate; do not add cycle detection.
- Add deterministic regression coverage for concurrent cross-index lookups and the relevant snapshot, concurrency, and panic-retry cases.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `blackboard-indexes`: Define lock-free callback execution, concurrent speculative extraction, and the preserved snapshot and incremental catch-up guarantees.

## Impact

- Index catch-up and result storage in `index.go`, with focused tests in `index_test.go`.
- Index API documentation in `index.go`, `doc.go`, and `README.md`.
- No public API signature changes or new dependencies are anticipated.
