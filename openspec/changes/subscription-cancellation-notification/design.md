# Design

## Context

`Cancel()` marks shared subscription state terminal, removes it from the history's wake-up registry, and signals the worker under the history mutex. The worker dispatches user code outside that mutex. It currently has two normal cancellation exits: its main loop's canceled check and the check after a filter accepts a fact. The checked-in `OnError` implementation, specified by the completed `subscription-error-handlers` change, can still run and store a failure after cancellation.

## Goals / Non-Goals

**Goals:** Reuse the worker's existing serialization to provide a safe point for resource cleanup without introducing a second synchronization protocol.

**Non-Goals:** A blocking join API, draining pending facts, changing when work is admitted, or treating abnormal worker termination as a cancellation signal.

## Decisions

### Notify at a shared normal exit on the worker

Converge both cancellation exits on a single shutdown path. Invoke the configured notification there, outside the history mutex, as the worker's last user callback. No new goroutine, wait group, or per-handle flag is needed: copies already share one state, and only its one worker can reach the notification. Keep clearing callback references at exit, including the new option.

Invoking from `Cancel()` could overlap active user code or require it to wait, creating a self-cancellation deadlock. An unconditional deferred notification would also run on panic or `runtime.Goexit`; keep deferred reference cleanup separate from normal cancellation notification.

### Keep the existing admission and error rules

Do not add a cancellation check between an admitted message callback and its error handler. Let the handler's result take effect before reaching the shutdown path so `Error()` in the notification sees the final disposition. If a filter returns true after cancellation, keep the existing post-filter check so no new message callback is admitted. Previously admitted completion callbacks can finish; pending boundaries are not drained.

Moving notification earlier, such as immediately after the message callback returns, would race with the handler and make cleanup unsafe if the handler still uses those resources.

### Configure shutdown the same way as other callbacks

Use the existing subscription option pattern: validate nil synchronously, store the callback in the per-subscription configuration, and let the last option of that kind win. A separate join handle or a composable hook list would add API and ordering rules without addressing anything required by #16.

## Risks / Trade-offs

- User code that never returns delays shutdown notification. Document that callbacks must not wait for their own notification and that the notification itself must return for the worker goroutine to exit.
- Notification can begin before an external caller resumes from `Cancel()`. Document the guarantee in terms of completed subscription processing, not the caller's return.
- Independent subscriptions can still use shared resources concurrently. The notification covers only the subscription it belongs to.

## Migration Plan

Existing callers need no changes. Owners can opt in to release subscription-owned resources or signal their own waiter once no subscription processing will use them.
