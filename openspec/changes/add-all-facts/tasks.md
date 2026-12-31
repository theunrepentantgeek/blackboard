# Tasks

## 1. Unfiltered fact snapshots

- [x] 1.1 Add `TestAll` cases in `query_test.go` for ordered duplicates across source lifetimes, exact-type and board isolation including a nil fact, empty and invalid boards, and shallow results with independent slice storage. Run `go test ./... -run '^TestAll'` and confirm the tests first fail because the method is missing.
- [x] 1.2 Extract `Query`'s fact-only snapshot capture in `blackboard.go` into a private helper that copies under the history lock. Return that snapshot directly from `All[F]()`. Keep `Query`'s nil-predicate check, filtering outside the lock, and clearing of rejected references. Verify with `go test ./... -run '^(Test(All|Query)|TestHistoryConsumersRejectInvalidKindsWithoutHoldingLocks)'`.
- [x] 1.3 Exercise `All` alongside `Query` in the concurrent history-prefix test, retaining the existing `Query` coverage. Verify both reads with `go test -race ./... -run '^TestQueryConcurrentSnapshotsAreHistoryPrefixes$'`.
- [x] 1.4 Document the typed slice result in the method comment, `doc.go`, and README. Replace the README's always-true predicate recommendation with `All[F]()`, and add an executable `ExampleBlackboard_All` in `example_test.go`. Verify with `go test ./... -run '^ExampleBlackboard_(All|Query)$'`.

## 2. Integration checks

- [x] 2.1 Run `task verify` and `openspec validate add-all-facts --strict`. Check the diff against the delta spec to confirm that the new method does not change `Query`, source and subscription behavior, or retained state.
