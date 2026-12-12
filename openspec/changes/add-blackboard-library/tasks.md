# Tasks

## 1. Module and retained state

- [ ] 1.1 Create `go.mod` for `github.com/theunrepentantgeek/blackboard` targeting Go 1.27, and add package documentation describing one board per cause rather than an event bus; verify `go list ./...` resolves the package.
- [ ] 1.2 Implement constructor-only `Blackboard`, exact-type history lookup, and generic `Post[T]` in `blackboard.go`; add focused `blackboard_test.go` cases for independent boards, distinct defined types, explicit interface types, nil values, duplicate entries, retained order, and concurrent appends; verify those cases pass with the race detector.
- [ ] 1.3 Document retained-history memory growth, normal Go assignment semantics, invalid zero values, and the no-copy board constraint alongside the API; verify examples and declarations use the requested Go 1.27 method API and constructor spelling.

## 2. Continuous subscription delivery and lifecycle

- [ ] 2.1 Add shared-state `Subscription` handles and `Subscribe[T]`, with atomic history registration, a cursor starting at zero, coalesced wakeups, and one serial worker per subscription; add `subscription_test.go` cases proving historical replay without another post, live continuation, and registration/post overlap without omissions or duplicates; verify these cases pass under `go test -race`.
- [ ] 2.2 Implement non-blocking, idempotent `Cancel()` with synchronized callback admission, unregistration, and wakeup of idle workers; add coordinated tests for idle exit, cancellation during a callback, terminal behavior, copied handles, and callback self-cancellation; verify worker termination after user code returns without relying on process-wide goroutine counts.
- [ ] 2.3 Add tests holding one callback open while posting and running another subscription; verify posting completes, the second subscription progresses, and the first subscription never overlaps callbacks.
- [ ] 2.4 Add coordinated concurrency tests for a post at the idle/wait boundary, common ordering across concurrent subscribers, and callbacks that post or subscribe reentrantly; verify no extra post or timer is needed to trigger delivery and no library-induced deadlock occurs.
- [ ] 2.5 Add a compiling cause-lifecycle example in `example_test.go` and document asynchronous replay, safe publication of self-referential handles, callback-admission semantics, and cancellation ownership; verify the example completes with `go test`.

## 3. Filtered processing

- [ ] 3.1 Implement `SubscribeWithFilter[T]` using the same history and worker path, with predicate execution outside locks and a cancellation check before callback admission; add tests for accepted and rejected historical/live entries, predicate execution count, serial filter/callback execution, and an unaffected unfiltered subscriber; verify the focused tests pass.
- [ ] 3.2 Add a coordinated test that cancels while a predicate is blocked, then releases it; verify cancellation returns before release, the entry's callback is never admitted, and the worker exits.
- [ ] 3.3 Document filter ordering and subscription-local skipping, and reject nil callbacks, explicitly nil filters, and invalid zero-value receivers with synchronous panics; verify invalid-input tests start no workers and valid filtered examples compile.

## 4. Observable errors and explicit recovery

- [ ] 4.1 Implement synchronized `Error()` and `ClearError()` with callback failure consuming its entry and pausing subsequent filters and callbacks; add tests using a sentinel error, messages posted during the pause, recovery without another post, no replay of the failed entry, and unaffected peer subscriptions; verify the focused tests pass.
- [ ] 4.2 Cover clearance with no stored error, clearance racing an active failing callback, repeated failures, cancellation while errored, and concurrent inspection/clearance/cancellation on copied handles; verify canceled workers never restart and the race detector reports no races.
- [ ] 4.3 Document the no-retry recovery contract, callback panic behavior, preserved callback errors after cancellation, and no-op clearance after cancellation; add a compiling error/recovery example and verify its observed sequence skips the failed entry.

## 5. Integrated contract checks

- [ ] 5.1 Run `gofmt` on the delivered Go files, `go vet ./...`, `go test ./...`, and `go test -race ./...`; verify formatting is clean, examples compile, and all behavior and concurrency cases pass.
- [ ] 5.2 Cross-check the delivered API, examples, and focused tests against both capability specs, including cause isolation, historical/live continuity, exact type identity, error consumption, and terminal cancellation; verify no persistence, eviction, board reset, automatic retry, or event-bus API was introduced.
