# Type Completion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Seal an exact message type, reject later posts, and let independent subscriptions drain and finalize through functional options.

**Architecture:** Extend the existing per-type history with a permanent seal. Keep all user code on the serial subscription worker outside locks; admit finalization under the same mutex as cancellation. Apply `SubscriptionOption func(*config)` functions to a fresh internal config, validate filters during application, then initialize the subscription from that config.

**Tech Stack:** Go 1.27, standard-library synchronization and `testing/synctest`, existing Gomega assertions.

**Spec:** `specs/blackboard-state/spec.md`, `specs/blackboard-subscriptions/spec.md`, and `design.md`, relative to this change.

## Global Constraints

- Retain the existing Go 1.27 generic-method API.
- Add no runtime dependencies.
- Keep user code outside library locks.
- Preserve exact-type identity, cause-lifetime retained history, ordinary assignment semantics, and independent serial asynchronous subscriptions.
- Cancellation is non-blocking and terminal; an admitted callback can finish.
- Callback failures consume the failing entry and pause processing until explicitly cleared.
- No board-wide completion, automatic propagation between types, reopening, history eviction, retries, or panic recovery.
- This file plans implementation only; creating these artifacts does not authorize implementation.

## File Map

| File | Responsibility |
|---|---|
| `blackboard.go` | Per-type seal, `Complete[T]()`, `Post[T](message T) error`, and `ErrTypeComplete` |
| `options.go` (new) | `SubscriptionOption func(*config)`, internal `config`, and config-mutating `WithFilter` and `WhenComplete` |
| `subscription.go` | Config-first option validation/application and subscription initialization, removal of `SubscribeWithFilter`, worker-side completion admission and cleanup |
| `completion_test.go` (new) | Board sealing, post rejection, drain/finalization, and lifecycle races |
| `options_test.go` (new) | Option replacement and cross-type filter rejection |
| `validation_test.go`, `filter_test.go`, `error_test.go` | Existing API migration and directly related validation/recovery regressions |
| `example_test.go`, `doc.go` | Public API migration and safe channel-finalization usage |

## Review Focus

- Completing a never-posted type must prevent its later history from reopening: pin in `TestCompleteEmptyTypeAndRepeatedCalls` in group 1.
- Registration racing with completion must not strand a worker or omit accepted history: pin in `TestCompletionConcurrentPostAndSubscribe` in group 3.
- A last-entry callback error must delay finalization despite cursor exhaustion: pin in `TestCompletionWaitsForFinalErrorClearance` in group 3.
- Cancellation after finalization admission must not block or interrupt that callback: pin in `TestCancelDuringCompletionCallback` in group 3.
- Replacing an option must not hide an invalid earlier option: pin in `TestOptionsRejectInvalidInputsBeforeWorker` in group 2.

## 1. Seal exact-type histories and return post errors

**Files:** Modify `blackboard.go`, `doc.go`; create `completion_test.go`.

**Interfaces:** Produces `ErrTypeComplete`, `Post[T any](message T) error`, and `Complete[T any]()`. Existing `Subscribe` is sufficient to verify retained history in this group; completion notification is added in group 3.

- [ ] 1.1 Add failing `TestCompleteRejectsLaterPosts` and `TestCompleteEmptyTypeAndRepeatedCalls` in `completion_test.go`. Assert successful posts return nil; complete populated and empty types, repeat completion sequentially and concurrently, then check `errors.Is(b.Post(value), ErrTypeComplete)`. Assert late replay contains only accepted entries; cancel test subscriptions so workers exit. Verify the rejection assertion fails or the new API does not compile before implementation.

  ```go
  g.Expect(b.Post(1)).To(Succeed())
  b.Complete[int]()
  b.Complete[int]()
  g.Expect(errors.Is(b.Post(2), ErrTypeComplete)).To(BeTrue())
  sub, replay := capture[int](b)
  defer sub.Cancel()
  synctest.Wait()
  g.Expect(*replay).To(Equal([]int{1}))
  ```

- [ ] 1.2 Add table-driven `TestCompletePreservesExactTypeAndBoardIsolation` for a defined string versus `string`, `any` versus a concrete pointer, and a second board; only the completed exact type on the original board rejects posts. Extend invalid-board tests to assert `Complete[int]()` panics on nil and zero-value boards. Run `go test ./... -run 'Test(Complete|Post)'`; expect red from missing completion/error-return behavior.
- [ ] 1.3 Implement `ErrTypeComplete` as a stable `errors.New` sentinel, add the mutex-protected history seal, implement idempotent `Complete[T any]()`, and change `Post[T any](message T) error` in `blackboard.go`. Serialize seal checks and appends under the history mutex; signal workers without invoking user code, waiting, or closing wake channels. Verify the tests from 1.1 and 1.2 pass.
- [ ] 1.4 Update `Post` and `Complete` Go documentation and the posting contract in `doc.go`, explaining rejection, exact-type scope, empty-type sealing, retained replay, and the lack of automatic completion propagation. Run `go test ./... -run 'Test(Complete|Post)'` and `go vet ./...`; expect success.
- [ ] 1.5 Commit only this group's source, tests, and documentation after the checks pass; verify the commit's file list contains no unrelated changes.

## 2. Replace the filtering method with validated functional options

**Files:** Create `options.go`, `options_test.go`; modify `subscription.go`, `filter_test.go`, `error_test.go`, `validation_test.go`, `example_test.go`, `doc.go`.

**Interfaces:** Consumes the unchanged typed callback/filter behavior. Produces `type SubscriptionOption func(*config)` with unexported, non-generic `config`, `WithFilter[T any](predicate func(T) bool) SubscriptionOption`, `WhenComplete(callback func()) SubscriptionOption`, and `Subscribe[T any](callback func(T) error, options ...SubscriptionOption) Subscription`. Registration initializes subscription state from the fully configured config and stores the completion function for group 3; it does not invoke it yet.

- [ ] 2.1 Migrate every `SubscribeWithFilter(callback, predicate)` use to `Subscribe(callback, WithFilter(predicate))`, including external-package examples and nil-input tests. Rename the filtered example to a valid `ExampleBlackboard_Subscribe_filter`. Verify `rg -n 'SubscribeWithFilter' --glob '*.go' .` finds no remaining call sites once the old method is removed in 2.3.
- [ ] 2.2 Add failing `TestOptionsRejectInvalidInputsBeforeWorker` in `options_test.go`, covering nil option functions, nil filter/completion functions, a filter for the wrong exact type, and a mismatched filter followed by a valid replacement. Match the existing validation tests' worker/registry checks. Constructors may reject nil functions before registration. Add `TestWithFilterLastOptionWins`, proving only the second filter is called and the first is never evaluated. Add `TestOptionsUseIndependentConfigs`: reuse an option across subscriptions, override the filter for only one subscription, and assert each subscription receives only its own expected values. Run `go test ./... -run 'Test(Options|WithFilter|Filter|SubscribeRejects|ClearError)'`; expect red from the missing option API.

  ```go
  callback := func(int) error { return nil }
  g.Expect(func() { b.Subscribe(callback, nil) }).To(Panic())
  g.Expect(func() {
      b.Subscribe(callback,
          WithFilter(func(string) bool { return true }),
          WithFilter(func(int) bool { return true }),
      )
  }).To(Panic())
  g.Expect(func() {
      b.Subscribe(callback, WhenComplete(nil), WhenComplete(func() {}))
  }).To(Panic())
  ```

- [ ] 2.3 Define `type SubscriptionOption func(*config)` and unexported `config` in `options.go`; make `WithFilter` and `WhenComplete` return config-mutating functions. In `Subscribe[T]`, create a fresh config containing the exact subscription type, reject nil option functions, then apply options in order. Each filter option must check its type before assigning its predicate, preserving last-option-wins semantics without hiding invalid inputs. After all options succeed, extract the typed predicate with a checked assertion and initialize subscription state from the config, retaining the completion function. Do not retain or share the mutable config between subscriptions. Remove `SubscribeWithFilter` and reuse the existing filtering path. Verify all tests in 2.2 and existing filtering/recovery tests pass.
- [ ] 2.4 Update functional-option and invalid-input documentation in `doc.go` and exported Go comments. Keep zero-option subscriptions valid, state the runtime filter-type check and replacement semantics, and migrate the filtered example's posts to explicit error handling. Run `go test ./... -run 'Test(Options|WithFilter|Filter|SubscribeRejects|ClearError)|ExampleBlackboard_Subscribe_filter'`; expect success.
- [ ] 2.5 Commit only this group's API migration, tests, and documentation after the checks pass; verify no compatibility wrapper for `SubscribeWithFilter` remains.

## 3. Drain completed subscriptions and admit finalization safely

**Files:** Modify `subscription.go`, `completion_test.go`, `options_test.go`, `error_test.go`, `subscription_test.go`, `example_test.go`, `doc.go`.

**Interfaces:** Consumes the seal, post error, and functional-option APIs from groups 1 and 2. Produces exactly-once worker-side finalization and worker termination without changing `Cancel()`, `Error() error`, or `ClearError()` signatures.

- [ ] 3.1 Add failing `TestCompletionDrainsBeforeNotification`, `TestCompletionLateAndEmptyHistory`, and `TestCompletionWithoutNotificationExits`. Cover open-but-caught-up subscriptions, historical and live entries, a held final callback, an idle subscriber, all-filtered history, and late/empty sealed histories. Use `synctest.Wait` to prove completion is asynchronous and each finished worker exits; assert completion occurs once and never overlaps the final message callback. Run `go test ./... -run '^TestCompletion'`; expect red from missing finalization.

  ```go
  var got []int
  completions := 0
  b.Subscribe(func(value int) error {
      got = append(got, value)
      return nil
  }, WhenComplete(func() { completions++ }))
  g.Expect(b.Post(1)).To(Succeed())
  synctest.Wait()
  g.Expect(completions).To(BeZero())
  b.Complete[int]()
  synctest.Wait()
  g.Expect(got).To(Equal([]int{1}))
  g.Expect(completions).To(Equal(1))
  ```

- [ ] 3.2 Add failing `TestCompletionWaitsForFinalErrorClearance` and `TestCompletionDoesNotBlockPeer`. Hold a message callback with channels to prove `Complete` returns and a peer finishes independently; fail a final message, confirm its error remains observable and completion is absent, clear it, and confirm exactly one completion without replay. Include a completed history with remaining backlog after an earlier failure. Verify these tests fail before implementing worker completion.

  ```go
  b.Complete[int]()
  synctest.Wait()
  g.Expect(sub.Error()).To(BeIdenticalTo(failure))
  g.Expect(completions).To(BeZero())
  sub.ClearError()
  synctest.Wait()
  g.Expect(sub.Error()).To(Succeed())
  g.Expect(completions).To(Equal(1))
  ```

- [ ] 3.3 Add failing `TestCompletionSuppressedByCancel` for idle, errored, active-filter, and held final-message states. Add `TestCancelDuringCompletionCallback`, holding an admitted completion function while another goroutine calls `Cancel`; assert cancellation returns before release, completion runs once, and later controls cannot restart it. Add `TestWhenCompleteLastOptionWins`, asserting the replaced function never runs. Verify failures are missing/wrong completion behavior rather than timing assumptions.
- [ ] 3.4 Implement worker-side completion admission in `subscription.go`: check cancellation, then error pause, then backlog, then open-idle waiting, then sealed-and-drained completion. Set terminal completed state and unregister under the history mutex; release the mutex before invoking completion and exit afterward. Extend reference cleanup to the completion function, keep admitted message-error recording intact, and ensure controls cannot restart a completed subscription. Run all `TestCompletion`, `TestCancel`, and `TestWhenComplete` tests; expect success.
- [ ] 3.5 Add `TestCompletionConcurrentPostAndSubscribe` using coordinated concurrent posts, registrations, and repeated completion. Record each post's nil/error result; assert every live unfiltered subscription sees exactly the accepted entries in common order, no rejected entries, and one completion. Add `TestCompletionCallbackReentrant`, exercising posting another type, late subscription creation, repeated type completion, and controls through safely published handles. Run `go test -race ./... -run 'Test(Completion|Cancel|WhenComplete)'`; expect success without race reports or stranded synctest workers.
- [ ] 3.6 Add `ExampleBlackboard_Complete`, explicitly handling post errors and closing a subscriber-owned result channel only in `WhenComplete`; consume it to exhaustion and check stable example output. Update remaining examples to handle post results and update `doc.go` with late replay, final-entry error pauses, cancellation admission, callback reentrancy, nil input handling, normal panic behavior, and ownership when cancellation suppresses finalization. Run `go test ./... -run 'Example|Test(Completion|Cancel|WhenComplete)'`; expect success.
- [ ] 3.7 Commit this group's finalization behavior, focused tests, and documentation after the checks pass; verify the commit has no unrelated edits.

## 4. Integration verification

- [ ] 4.1 Run `gofmt -l blackboard.go subscription.go options.go completion_test.go options_test.go validation_test.go filter_test.go error_test.go subscription_test.go example_test.go doc.go`; expect no output. Run `go test ./...`, `go test -race ./...`, and `go vet ./...`; require all commands to succeed. Confirm `rg -n 'SubscribeWithFilter' --glob '*.go' .` has no matches and existing replay, exact-type, independent-worker, filtering, and recovery tests still pass.
- [ ] 4.2 Run `openspec validate add-type-completion --strict` and inspect the focused diff against the two delta specs. Verify every planned behavior is represented, all completed work is checked off, and no unrelated files or runtime dependencies were introduced.

## Workflow follow-up

- Archive the completed `add-blackboard-library` baseline before archiving this change so both modified capability paths exist in durable specs.
- Implementation starts only after leaving explore mode and an explicit implementation request; this capture does not execute this checklist.
