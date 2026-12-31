# Tasks

## 1. Posting API and migration

- [ ] 1.1 Remove the result from both `Post` methods in `blackboard.go` and `source.go`. Panic with the existing sentinels at the existing guards; retain the shared history lock and deferred unlock. Update the methods' and sentinels' Go docs. Verify the package builds with `go build ./...`.
- [ ] 1.2 Migrate repository callers, tests, and executable examples to statement calls, keeping `Open` and subscriber error handling intact. Adapt the existing rejection and race tests to assert the panic payload on the calling goroutine, including direct posts after source termination and posts through completed or canceled handles. Assert rejected facts are absent, accepted racing facts precede the terminal boundary, and the history remains usable after recovery. Verify with `go test -race ./... -run '^(Test(Source|NamedSource|DirectPost|Post|CompletionConcurrentPostAndSubscribe|QueryConcurrentSnapshotsAreHistoryPrefixes)|Example)'`.
- [ ] 1.3 Update `README.md` and `doc.go` with the breaking signatures, both panic conditions, the recommendation to choose one publishing style, and the need to finish posting before terminating a source. Verify the reference and migration examples match the implemented API and run `go test ./... -run '^Example'`.

## 2. Integration checks

- [ ] 2.1 Run `task verify`, `go test -race ./...`, and `openspec validate panic-on-invalid-post --strict`. Verify both posting methods return nothing and the diff introduces no additional admission rules or changes to subscriber error handling.

## Workflow follow-up

- When archiving, archive `split-source-outcomes` first, then `panic-on-invalid-post`, so the durable `Concurrent append ordering` requirement preserves both terminal outcomes and the new panic behavior.
