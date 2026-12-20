# Spec Delta

## ADDED Requirements

### Requirement: Error handlers decide whether failed subscriptions pause

The package SHALL expose `OnError(func(error) ErrorResult) SubscriptionOption`, with string-backed `ErrorResult` constants `PauseSubscription` and `ContinueSubscription`, represented as `"Pause"` and `"Continue"`. The handler SHALL run once per non-nil message callback error on the subscription worker outside library locks. A nil handler SHALL panic synchronously. An unrecognized result SHALL panic on the worker.

#### Scenario: An error is handled and processing continues

- **WHEN** a message callback fails and its error handler returns `ContinueSubscription`
- **THEN** the failed fact is consumed without retry
- **AND** the error is handled and is not stored
- **AND** the subscription processes subsequent facts and boundaries in order

#### Scenario: An error handler chooses to pause

- **WHEN** a message callback fails and its error handler returns `PauseSubscription`
- **THEN** the error is stored and processing pauses until cleared or canceled
- **AND** the failed fact is not retried

#### Scenario: Error visibility while the handler decides

- **WHEN** the error handler is running after a message callback fails
- **THEN** the pending failure is not yet visible through `Error()`
- **AND** `ClearError()` does not acknowledge or clear that pending failure
- **AND** a later `PauseSubscription` result stores the failure

#### Scenario: Invalid handler result

- **WHEN** the error handler returns a value other than `PauseSubscription` or `ContinueSubscription`
- **THEN** the subscription worker panics rather than silently continuing or pausing

#### Scenario: Error handler panics

- **WHEN** user code panics in an error handler
- **THEN** normal Go panic behavior applies without converting the panic into a subscription error

#### Scenario: Handler uses subscription controls

- **WHEN** an error handler invokes subscription controls through a safely published handle
- **THEN** those operations do not cause a library-induced deadlock

#### Scenario: Cancellation does not suppress the handler for a failed callback

- **WHEN** an admitted message callback returns an error after its subscription is canceled
- **THEN** its configured error handler still runs once
- **AND** `Cancel()` does not wait for the handler
- **AND** no later message or completion callback is admitted

#### Scenario: Handler finishes after cancellation

- **WHEN** cancellation occurs before or during the error handler
- **THEN** `PauseSubscription` stores the failure and later `ClearError()` has no effect
- **AND** `ContinueSubscription` handles the failure without storing it
- **AND** neither result reverses cancellation

#### Scenario: Completion follows a handled failure

- **WHEN** the final message before a retained boundary fails and the handler returns `ContinueSubscription`
- **THEN** the completion callback runs after the handler returns unless cancellation suppresses it
- **AND** no error clearance or new post is required

#### Scenario: Error handlers replace rather than compose

- **WHEN** a subscription supplies two valid error handler options
- **THEN** only the second handler runs for each callback error

## MODIFIED Requirements

### Requirement: Callback errors pause processing and remain observable

A subscription SHALL expose `Error() error`. Before failure it SHALL return nil. Unless handled by `OnError`, a non-nil message callback result SHALL become the stored error and pause all later history processing, including filters and boundary notifications, until cleared or canceled. Failure SHALL consume the failing fact and affect only that subscription.

#### Scenario: Failure stops later processing

- **WHEN** a message callback returns a non-nil error for a fact and no handler is configured or the handler chooses pause
- **THEN** `Error()` returns that error
- **AND** neither the next fact's filter or callback nor a pending boundary notification runs while the error remains uncleared

#### Scenario: Knowledge continues to accumulate during failure

- **WHEN** additional facts and boundaries are appended while a subscription is paused by an error
- **THEN** they remain available for processing after recovery
- **AND** opening new sources does not discard or collapse pending boundaries

#### Scenario: Failure of the final entry delays completion

- **WHEN** a message callback fails, no handler is configured or the handler chooses pause, and the last source closes after that fact
- **THEN** `WhenComplete` does not run while the error remains uncleared
- **AND** `ClearError()` permits the subscription to process the boundary without replaying the failed fact or requiring another post

### Requirement: Subscription behavior is configured with functional options

The package SHALL retain `type SubscriptionOption func(*config)` with unexported `config`, `WithFilter[T any](predicate func(T) bool) SubscriptionOption`, and `WhenComplete(callback func()) SubscriptionOption`. `Subscribe` SHALL apply options in order to a fresh config. Filters SHALL evaluate facts once each; `WhenComplete` SHALL configure boundary notifications. The last valid option of each kind SHALL replace earlier values.

#### Scenario: Filtering and completion options are combined

- **WHEN** a subscription supplies both `WithFilter(predicate)` and `WhenComplete(done)`
- **THEN** its message callback receives only accepted facts
- **AND** its completion callback runs at each boundary after all earlier facts have been consumed or filtered and all earlier message callbacks have returned successfully or their errors have been handled or cleared

#### Scenario: Repeated filters replace rather than combine

- **WHEN** a subscription supplies two valid filter options
- **THEN** only the second filter is evaluated for each fact

#### Scenario: Repeated completion options replace rather than compose

- **WHEN** a subscription supplies two valid completion options
- **THEN** only the second completion function is invoked at each boundary

#### Scenario: Options are reused across subscriptions

- **WHEN** an option is reused across subscriptions and one subscription supplies a later overriding option
- **THEN** the override affects only that subscription's configuration
- **AND** other subscriptions retain their independently configured behavior

### Requirement: Retained boundaries notify without terminating subscriptions

For each retained boundary a subscription reaches, its optional `WhenComplete` callback SHALL run once, serially on its worker outside library locks, unless canceled before admission. Earlier facts SHALL be consumed or filtered, and earlier callback errors handled or cleared, before notification. Processing SHALL continue after the callback returns; only `Cancel()` SHALL terminate the subscription.

#### Scenario: Catching up without a boundary is not completion

- **WHEN** a subscription consumes every current fact but there is no pending boundary, including when no sources have ever opened
- **THEN** it waits without invoking its completion callback

#### Scenario: The final message callback before a boundary is still active

- **WHEN** a boundary is retained after a fact whose message callback has not returned
- **THEN** the completion callback waits for that message callback to return and for any resulting error to be handled or cleared

#### Scenario: Sources reopen before a slow subscriber catches up

- **WHEN** a source closes the last registration and another source posts before a subscription reaches that boundary
- **THEN** the subscription invokes completion at the recorded position before delivering later facts
- **AND** reopening does not suppress the notification

#### Scenario: An idle subscriber observes completion

- **WHEN** a subscription waits without pending facts and the last source closes
- **THEN** it observes the boundary without another post or polling
- **AND** it remains available for later facts and boundaries

#### Scenario: An empty source lifetime completes

- **WHEN** a subscription encounters a boundary from an empty source lifetime
- **THEN** its completion callback runs once for that boundary without a message callback
- **AND** consecutive empty lifetimes produce separate notifications

#### Scenario: A subscription has no completion callback

- **WHEN** a subscription without `WhenComplete` encounters one or more boundaries
- **THEN** it consumes those boundaries without terminating
- **AND** it processes later facts normally until canceled

#### Scenario: Completion does not permit permanent output closure

- **WHEN** a completion callback returns without canceling its subscription and a later fact is posted
- **THEN** that subscription remains eligible to deliver the later fact
- **AND** the completion callback does not establish a final no-more-message guarantee

#### Scenario: A completion callback uses the board or subscription controls

- **WHEN** a completion callback posts an allowed fact, queries, subscribes, opens or closes a source, or invokes subscription controls through safely published handles
- **THEN** those operations do not cause a library-induced deadlock
- **AND** appended history remains available in order after the callback returns unless the subscription was canceled

#### Scenario: A completion callback cancels its own subscription

- **WHEN** a completion callback calls its subscription's `Cancel()` through a safely published handle
- **THEN** it can return without a library-induced deadlock
- **AND** no later message or boundary callback is admitted
- **AND** cancellation creates no extra completion notification

#### Scenario: A completion callback panics

- **WHEN** user code panics in a completion callback
- **THEN** normal Go panic behavior applies without converting that panic to a subscription error
