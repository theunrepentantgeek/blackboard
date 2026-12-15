# Tasks

## 1. Synchronous filtered snapshots

- [ ] 1.1 Add focused query cases in `query_test.go` for ordered matches and duplicates, exact-type/interface and board isolation, nil values, empty/no-match results, completed histories, nil predicates, and invalid boards; verify they fail against the missing Query API before implementing it.
- [ ] 1.2 Implement `(*Blackboard).Query[T any](predicate func(T) bool) []T` in `blackboard.go`: validate inputs, clone entries under the history mutex, unlock before serial predicate execution, compact the private snapshot, and clear the unused tail; document the method contract and verify `go test ./... -run '^TestQuery'` passes the basic cases.
- [ ] 1.3 Add ownership and lifecycle cases in `query_test.go`: modifying or appending to results cannot alter history or other results, pointer values remain shallow, repeated queries do not consume history, and querying an empty type leaves it open; verify these cases with `go test ./... -run '^TestQuery'`.
- [ ] 1.4 Update `doc.go`, README features/reference, and a query example in `example_test.go` to explain required predicates, snapshot membership, append order, completed histories, and shared references; verify the example with `go test ./... -run '^Example.*Query'`.
- [ ] 1.5 After Query's own tests pass against known posted values, replace `retained[T]` assertions in the five posting tests in `blackboard_test.go` and `TestCompleteEmptyTypeAndRepeatedCalls` in `completion_test.go` with Query calls using always-true predicates, preserve their expectations, and remove the helper and unused `slices` import; leave subscription-registration checks and subscription replay tests unchanged, verify no `retained[T]` references remain, and run `go test ./... -run '^(TestPost|TestCompleteEmptyTypeAndRepeatedCalls|TestQuery)'`.

## 2. Concurrency and reentrancy guarantees

- [ ] 2.1 Add deterministic channel-barrier tests using `testing/synctest` that block filtering while same-type posting and completion finish, then verify the query excludes the later post and a subsequent query includes it; run `go test ./... -run '^TestQuery'`.
- [ ] 2.2 Add focused cases for predicates posting, completing, and performing terminating nested queries on their own type; verify the original candidate sequence remains fixed and no operation deadlocks with `go test ./... -run '^TestQuery'`.
- [ ] 2.3 Add cases for a subscription callback querying its own type, queries progressing while a subscriber is blocked or errored without changing its progress/error, and a recovered predicate panic leaving subsequent board operations usable; verify with `go test ./... -run '^TestQuery'`.
- [ ] 2.4 Add a bounded concurrent workload covering queries alongside posts, completion, other queries, and subscription controls; use synchronized test state and verify accepted entries form consistent append-order prefixes with `go test -race ./... -run '^TestQuery'`.

## 3. Integration checks

- [ ] 3.1 Format changed Go files with `gofmt`, then run `go test ./...`, `go test -race ./...`, and `go vet ./...`; verify existing posting, subscription, error, and completion behavior remains passing.
- [ ] 3.2 Run `openspec validate add-history-query --strict` and inspect the implementation diff against the delta spec; verify every query requirement is covered and no latest-state resolution, dependency changes, or unrelated refactoring were introduced.
