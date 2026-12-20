# Tasks

## 1. Option and cancellation shutdown

- [x] 1.1 Add `AfterCancelation(func()) SubscriptionOption` and wire it into a shared normal worker exit outside library locks, leaving panic behavior and callback reference cleanup intact. Verify synchronous nil rejection, last-option-wins, and no notification for a source boundary alone in focused option and completion tests.
- [x] 1.2 Verify ordering and idempotence with channel-gated `synctest` cases: self-cancel, external cancel while a message is active, and repeated or concurrent calls through copied handles. Hold the notification open to prove `Cancel()` need not wait for it; verify notification can safely call subscription controls and that queued messages and completion callbacks stay suppressed.
- [x] 1.3 Extend cancellation tests to verify that an active filter or completion callback delays shutdown notification, that an accepting filter admits no message after cancellation, and that idle and error-paused workers notify without a post or error clearance.
- [x] 1.4 Extend error-cancellation tests so a blocked `OnError` keeps notification pending and the notification sees the final `Error()` value for default handling, pause, and continue. Check abnormal processing exit and notification panic with isolated tests that preserve normal Go behavior.
- [x] 1.5 Update public Go comments, package documentation, and README with the ordering guarantee, safe usage, and distinction from `WhenComplete`. Add a runnable example that releases subscription-owned resources or signals a waiter, and verify it through `go test`.

## 2. Integration

- [x] 2.1 Run `go test ./...` and `go test -race ./...` to verify subscription, source boundary, and error handling behavior together.
