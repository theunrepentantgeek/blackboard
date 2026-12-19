# Tasks

## 1. Index API and keyed results

- [ ] 1.1 Add `CreateIndex`, `Index`, `Lookup`, and `GetByKey` with comparable keys and pointer-owned state; test invalid inputs, pointer sharing, independent indexes, exact types, and board isolation.
- [ ] 1.2 Implement ordered, duplicate-preserving keyed results and zero/one/many `GetByKey` behavior; test nil and zero facts, empty matches, independent result slices, and shallow references.
- [ ] 1.3 Document the API, key stability, Go map key semantics, pointer ownership, the no-copy rule, the single-use index antipattern, and shared reference synchronization in Go documentation and the README; verify examples use the public API.

## 2. Incremental snapshots and lifecycle

- [ ] 2.1 Implement per-index synchronization, fixed-snapshot copying, and incremental cursor advancement across segmented history; test first and subsequent lookups, key-function call counts, duplicates, and empty or repeated source boundaries.
- [ ] 2.2 Verify a blocked key function does not hold the history lock: test concurrent posts, snapshot exclusion, later catch-up, queries, subscriptions, and source lifetimes.
- [ ] 2.3 Preserve index consistency and unlock on key-function or map-operation panic; test recovery and retry without duplicating already indexed facts.
- [ ] 2.4 Document lookup snapshot semantics, absence versus completion, per-index serialization, same-index key-function reentrancy restriction, and memory costs; verify documentation matches the implemented contract.

## 3. Integration verification

- [ ] 3.1 Run focused index tests and the existing query, source, and subscription tests, including race detection where supported; confirm existing behavior remains unchanged.
