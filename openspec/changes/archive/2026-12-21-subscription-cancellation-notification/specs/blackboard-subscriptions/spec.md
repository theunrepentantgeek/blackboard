# Spec Delta

## ADDED Requirements

### Requirement: Cancelled subscriptions notify after processing stops

The package SHALL expose `AfterCancelation(func()) SubscriptionOption`. If configured, the callback SHALL run exactly once on the subscription worker, outside library locks, on normal cancellation shutdown after all admitted work and resulting error handling finish. `Cancel()` SHALL NOT wait for the notification. Cancellation SHALL NOT itself generate a `WhenComplete` notification.

#### Scenario: Another goroutine cancels an active callback

- **WHEN** another goroutine calls `Cancel()` while a message callback is blocked and later facts and a source boundary are pending
- **THEN** `Cancel()` returns without waiting for the message callback
- **AND** the cancellation notification runs only after the message callback returns
- **AND** the later facts and pending completion callback are not dispatched

#### Scenario: A message callback cancels its own subscription

- **WHEN** a message callback calls `Cancel()` through its safely published handle and then returns
- **THEN** the control call returns without waiting for the notification
- **AND** the notification runs after the message callback returns

#### Scenario: A filter or completion callback is active during cancellation

- **WHEN** cancellation occurs during an admitted filter or `WhenComplete` callback
- **THEN** the cancellation notification waits for that code to return
- **AND** an active filter does not admit its message callback after cancellation

#### Scenario: An admitted message fails after cancellation

- **WHEN** an admitted message callback returns an error after its subscription is canceled
- **THEN** the cancellation notification waits for any configured `OnError` handler to return and for the resulting error disposition to be applied
- **AND** `Error()` in the cancellation notification observes the stored error if there is no handler or the handler returns `PauseSubscription`, and observes no error if the handler returns `ContinueSubscription`

#### Scenario: Idle or paused subscriptions can notify

- **WHEN** an idle subscription or a subscription paused by a stored error is canceled
- **THEN** the notification runs without requiring a new post or `ClearError()`

#### Scenario: Repeated cancellation notifies once

- **WHEN** callers repeatedly or concurrently cancel through copies of one subscription handle
- **THEN** that subscription invokes its cancellation notification exactly once
- **AND** notification can begin before an external call to `Cancel()` returns

#### Scenario: Notification uses subscription controls

- **WHEN** the cancellation notification calls `Cancel()`, `Error()`, or `ClearError()` through a safely published handle
- **THEN** those operations do not cause a library-induced deadlock
- **AND** the subscription stays canceled without a second notification

#### Scenario: Cancellation does not recover user panics

- **WHEN** a subscription callback panics instead of unwinding normally, or the cancellation notification itself panics
- **THEN** normal Go panic behavior applies
- **AND** an abnormal exit from processing is not a cancellation notification trigger

### Requirement: Cancellation notification is an optional replaceable subscription option

`AfterCancelation` SHALL panic synchronously for a nil callback. The last valid `AfterCancelation` option SHALL replace earlier ones for that subscription. Without the option, cancellation SHALL not invoke a shutdown callback.

#### Scenario: A nil notification cannot be overridden

- **WHEN** `AfterCancelation(nil)` is supplied or attempted before a valid replacement
- **THEN** it panics on the calling goroutine before a worker starts

#### Scenario: The final notification option wins

- **WHEN** two valid `AfterCancelation` options are supplied to one subscription and it is canceled
- **THEN** only the second notification runs

#### Scenario: A source boundary is reached without cancellation

- **WHEN** a subscription reaches a source boundary and remains active
- **THEN** its cancellation notification does not run
