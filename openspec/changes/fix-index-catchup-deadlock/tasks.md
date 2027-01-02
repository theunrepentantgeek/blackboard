# Tasks

## 1. Concurrent index catch-up

- [x] 1.1 Add a deterministic regression in `index_test.go` coordinating two catching-up indexes whose key functions consult each other through terminating nested calls; verify it exposes the existing circular wait and checks both lookup results.
- [x] 1.2 Implement speculative extraction and ordered, conditional per-fact commits in `index.go`; verify the cross-index regression and focused tests for overlapping extraction, duplicate posts, boundaries, and reuse of committed history.
- [x] 1.3 Preserve each call's captured snapshot when later lookups commit newer facts; verify overlapping-snapshot tests for both `Lookup` and `GetByKey`, including a later post that changes the match count.
- [x] 1.4 Preserve panic propagation and retry behavior during concurrent extraction and map access; verify the existing panic tests and a case where another lookup commits the fact that caused a panic.
- [x] 1.5 Update `index.go`, `doc.go`, and `README.md` to describe concurrent and repeated key extraction, caller synchronization, stable keys, and terminating dependency chains; verify no index documentation still promises serialized callbacks or exactly-once extraction.

## 2. Integration verification

- [x] 2.1 Run the index tests with the race detector and verify concurrent lookup, posting, snapshot, and panic tests pass without races.
- [x] 2.2 Run the repository's `task verify` checks and confirm tests, lint, formatting, and vet pass.
