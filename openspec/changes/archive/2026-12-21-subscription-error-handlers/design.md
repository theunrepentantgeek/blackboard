# Design

## Context

See the proposal for motivation and the subscription delta for the behavioral contract. The worker advances its cursor before invoking a message callback, and currently uses a stored failure to block further dispatch. Subscription controls synchronize on the history mutex; callbacks run outside that mutex.

## Goals / Non-Goals

**Goals:** Preserve the existing default, serial ordering, non-blocking cancellation, and control-method safety while permitting an error to be handled immediately.

**Non-Goals:** Retry failed facts, handle errors from filters or completion callbacks, or change the lifetime of a subscription.

## Decisions

### String-backed decisions

Expose `ErrorResult` as a string-backed type with `PauseSubscription = "Pause"` and `ContinueSubscription = "Continue"`, and `OnError(func(error) ErrorResult)` as a functional option. Readable values help debugging; integer ordering has no meaning here. An invalid result is a programming error and panics on the worker, rather than silently selecting a fallback. Follow existing option validation and last-option-wins conventions.

### Decide before publishing

Invoke the handler on the subscription worker outside library locks after a callback fails. Only publish the callback error under the history mutex if the handler chooses pause, or if there is no handler. A continue result never stores the error. This avoids transient observable errors that the handler ultimately handles; a concurrent `ClearError()` during the handler cannot pre-clear the future decision. Keep the existing cursor advancement so neither path retries the failed fact.

An alternative is to publish first and clear on continue, but that exposes a transient failure and permits clearance to race with the handler's decision.

### Cancellation does not suppress error handling

Treat the error handler as part of finishing an admitted message callback, not as a new message or completion callback. Invoke it even when the message callback cancels its own subscription or cancellation occurs before the handler begins. `Cancel()` never waits for user code. If the handler chooses pause, publish the error even after cancellation, preserving observability of unhandled failures; continue discards it. No result can restart the subscription or admit later messages or completion notifications.

An alternative is to suppress the handler when cancellation wins an admission race, but that would prevent a handler from handling every error from an already-admitted message callback.

## Risks / Trade-offs

- A blocked handler delays this subscription's next fact or boundary and can outlive cancellation -> Run it without library locks so cancellation, posting, and other subscriptions remain independent; document the serial behavior.
- `Error()` cannot expose a pending failure while its handler runs -> The handler receives that error directly, and only unhandled errors are published.
- Invalid results or handler panics trigger normal Go panic behavior -> Document the contract and cover it in isolated tests.

## Migration Plan

Existing callers need no changes: without `OnError`, errors continue to pause and remain observable until cleared. Callers opt in per subscription. Removing the option restores the previous behavior.
