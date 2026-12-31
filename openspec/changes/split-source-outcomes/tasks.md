# Tasks

## 1. Producer outcomes and fact readers

- [ ] 1.1 Add focused source tests for both terminal call orders, concurrent `Complete`/`Cancel` through copies, zero-value handles, and a post racing cancellation. Replace `Close` with `Complete` and `Cancel`, migrate existing Go call sites according to intent, and document both methods. Verify one retained boundary with the winning outcome, accepted facts before that boundary, and `ErrSourceClosed` afterward with `go test -race ./... -run '^Test(Source|NamedSource|DirectPost)'`.
- [ ] 1.2 Add mixed-history cases to the existing snapshot and index suites. Update `snapshotFacts` and index catch-up to skip both boundary kinds, update the reader doc comments, and preserve rejection of invalid kinds. Verify retained canceled-source facts, facts after either boundary, and no predicate or key calls for boundaries with `go test ./... -run '^Test(All|Query|Index|HistoryConsumersRejectInvalidKindsWithoutHoldingLocks)'`.

## 2. Subscription outcomes and migration guidance

- [ ] 2.1 Add `WhenCancelled` and route cancellation boundaries to it on the existing worker, with independent option replacement and nil validation. In `completion_test.go` and `options_test.go`, cover mixed live and replayed outcomes, empty canceled sources, filtering, a pending cancellation paused by an earlier error, and suppression after subscription cancellation. Verify the callbacks receive the correct names in order without shutting down delivery or invoking `AfterCancelation` with `go test ./... -run '^Test(Completion|WhenCancelled|SourceCancellation)'`.
- [ ] 2.2 Add a milestone case in `source_completion_test.go` covering live delivery and replay with one watched cancellation, plus an unwatched cancellation that does not impede an otherwise successful milestone. Verify that `WhenCancelled` composes with the milestone and does not satisfy a watched name with `go test ./... -run '^TestWhenAllSourcesComplete'`.
- [ ] 2.3 Update `README.md`, `doc.go`, the option comments, and executable examples to show explicit success, deferred cancellation, the success-only milestone, and the distinction from subscription shutdown. Verify examples with `go test ./... -run '^Example'` and confirm no remaining source `Close` calls in Go or current user-facing docs.

## 3. Integration checks

- [ ] 3.1 Run `task verify`, `go test -race ./...`, and `openspec validate split-source-outcomes --strict`. Check the diff against both deltas to confirm source termination changes neither the existing posting rules nor subscription lifetime controls.
