# blackboard-subscriptions Specification

## Purpose

Let independent participants process a board's accumulated and newly posted knowledge with typed callbacks, filtering, recoverable errors, and explicit lifetime control.

## Requirements

### Requirement: Typed subscription creation

The board SHALL expose `Subscribe[F any](callback func(F) error, options ...SubscriptionOption) Subscription`, accepting zero or more options. `SubscribeWithFilter` SHALL remain absent. A subscription SHALL process only facts and boundaries retained under the exact type `F`. Subscriptions SHALL be constructed through this method; a zero-value `Subscription` SHALL be invalid.

#### Scenario: Only the requested type is delivered

- **WHEN** a board contains facts and boundaries under two distinct types and a subscription is created for one type
- **THEN** it processes only facts and boundaries retained under the requested type

#### Scenario: No options are supplied

- **WHEN** an application calls `Subscribe(callback)`
- **THEN** it creates an unfiltered subscription with no completion callback
- **AND** it processes boundaries without terminating and remains active until canceled

### Requirement: Invalid subscription inputs fail synchronously

Nil fact callbacks, nil options, explicitly nil filter or completion functions, and filters whose argument type differs from `F` SHALL cause a synchronous panic before any worker starts. An invalid supplied option SHALL NOT be hidden by a later replacement. Control operations on a zero-value `Subscription` SHALL panic synchronously.

#### Scenario: Participant registration is invalid

- **WHEN** an application supplies a nil callback or explicitly supplies a nil filter
- **THEN** registration panics on the calling goroutine without starting a subscription worker

#### Scenario: A subscription was not constructed through a board

- **WHEN** `Cancel()`, `Error()`, or `ClearError()` is called on a zero-value subscription
- **THEN** the operation panics on the calling goroutine

#### Scenario: A completion function or option is nil

- **WHEN** registration supplies a nil option or an explicitly nil completion function
- **THEN** a synchronous panic occurs before a worker is started

#### Scenario: A filter has the wrong type

- **WHEN** `Subscribe[int]` receives `WithFilter(func(string) bool { return true })`
- **THEN** registration panics synchronously without starting a worker

#### Scenario: A later option cannot hide invalid input

- **WHEN** an invalid option is followed by a valid option of the same kind
- **THEN** validation still panics synchronously before starting a worker

### Requirement: Historical and live delivery form one continuous sequence

Each subscription SHALL start at the beginning of its exact type's retained history and continue with future accepted facts and boundaries in append order until cancellation. Historical processing SHALL begin asynchronously without another post. Registration concurrent with posting or source termination SHALL NOT omit or duplicate retained facts or boundaries.

#### Scenario: Historical delivery requires no new contribution

- **WHEN** facts or boundaries already exist and a matching subscription is created
- **THEN** the subscription processes them without another post
- **AND** subscription creation does not wait for callbacks to finish

#### Scenario: Posting overlaps registration

- **WHEN** a fact is successfully posted concurrently with creation of a matching subscription
- **THEN** an unfiltered subscription that remains active and whose callbacks succeed processes the fact exactly once

#### Scenario: New knowledge follows historical knowledge

- **WHEN** additional facts or boundaries are appended while a subscription is processing retained history
- **THEN** it processes older history before those newer facts or boundaries

#### Scenario: Registration overlaps type completion

- **WHEN** a subscription is created concurrently with the last source for its type completing or being canceled
- **THEN** it can process the entire retained history, including that boundary, without another post
- **AND** it remains active afterward

#### Scenario: A late subscription replays every historical boundary

- **WHEN** history contains fact `a`, a completion boundary, fact `b`, and a cancellation boundary before a subscription with both callbacks joins
- **THEN** it observes `a`, completion, `b`, and source cancellation in that order
- **AND** boundaries are not collapsed into a single historical catch-up notification
- **AND** historical processing and source outcome callbacks can begin before `Subscribe` returns

### Requirement: Independent serial asynchronous dispatch

Each subscription SHALL dispatch automatically on its own goroutine and process at most one fact or boundary at a time. Its filters, fact callbacks, and completion callbacks SHALL NOT overlap with one another. Different subscriptions SHALL progress independently; no relative callback order across subscriptions SHALL be guaranteed.

#### Scenario: One participant cannot process two entries concurrently

- **WHEN** a subscription's fact callback is still processing a fact and another fact or boundary is available
- **THEN** processing of that next entry waits until the callback returns

#### Scenario: Another participant can make progress

- **WHEN** one subscription's callback blocks or returns an error
- **THEN** a different active subscription can continue processing its own facts and boundaries

#### Scenario: A completion callback blocks later facts

- **WHEN** a completion callback is active and a new source posts a fact for the same type
- **THEN** posting and other subscriptions can make progress
- **AND** that subscription does not process the fact until its completion callback returns

### Requirement: Filtered entries advance only their own subscription

A filtered subscription SHALL evaluate its predicate once per examined fact before invoking its fact callback. False SHALL skip that callback and advance past the fact; true SHALL pass the same fact to the callback. Boundaries SHALL NOT be passed to or suppressed by filters. Filtering SHALL NOT change retained history or another subscription's progress.

#### Scenario: Historical and live entries use the same filter

- **WHEN** historical and newly posted facts contain both matching and non-matching values
- **THEN** the fact callback receives only accepted facts, in append order

#### Scenario: Rejected knowledge remains available to other participants

- **WHEN** one subscription rejects a fact and another unfiltered subscription reads that type's history
- **THEN** the unfiltered subscription receives the fact

#### Scenario: Every fact before a boundary is filtered out

- **WHEN** a subscription rejects every fact preceding a retained source boundary
- **THEN** its configured callback for that outcome still runs once
- **AND** its filter is never invoked for the boundary

### Requirement: Callback errors pause processing and remain observable

A subscription SHALL expose `Error() error`. Before failure it SHALL return nil. Unless handled by `OnError`, a non-nil fact callback result SHALL become the stored error and pause all later history processing, including filters and boundary notifications, until cleared or canceled. The subscription SHALL move past the failed fact without retrying it; failure SHALL affect only that subscription.

#### Scenario: Failure stops later processing

- **WHEN** a fact callback returns a non-nil error for a fact and no handler is configured or the handler chooses pause
- **THEN** `Error()` returns that error
- **AND** neither the next fact's filter or callback nor a pending boundary notification runs while the error remains uncleared

#### Scenario: Knowledge continues to accumulate during failure

- **WHEN** additional facts and boundaries are appended while a subscription is paused by an error
- **THEN** they remain available for processing after recovery
- **AND** opening new sources does not discard or collapse pending boundaries

#### Scenario: Failure of the final entry delays completion

- **WHEN** a fact callback fails, no handler is configured or the handler chooses pause, and the last source closes after that fact
- **THEN** `WhenComplete` does not run while the error remains uncleared
- **AND** `ClearError()` permits the subscription to process the boundary without replaying the failed fact or requiring another post

### Requirement: Error handlers decide whether failed subscriptions pause

The package SHALL expose `OnError(func(error) ErrorResult) SubscriptionOption`, with string-backed `ErrorResult` constants `PauseSubscription` and `ContinueSubscription`, represented as `"Pause"` and `"Continue"`. The handler SHALL run once per non-nil fact callback error on the subscription worker outside library locks. A nil handler SHALL panic synchronously. An unrecognized result SHALL panic on the worker.

#### Scenario: An error is handled and processing continues

- **WHEN** a fact callback fails and its error handler returns `ContinueSubscription`
- **THEN** the subscription moves past the failed fact without retrying it
- **AND** the error is handled and is not stored
- **AND** the subscription processes subsequent facts and boundaries in order

#### Scenario: An error handler chooses to pause

- **WHEN** a fact callback fails and its error handler returns `PauseSubscription`
- **THEN** the error is stored and processing pauses until cleared or canceled
- **AND** the failed fact is not retried

#### Scenario: Error visibility while the handler decides

- **WHEN** the error handler is running after a fact callback fails
- **THEN** the pending failure is not yet visible through `Error()`
- **AND** `ClearError()` does not clear that pending failure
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

- **WHEN** an admitted fact callback returns an error after its subscription is canceled
- **THEN** its configured error handler still runs once
- **AND** `Cancel()` does not wait for the handler
- **AND** no later fact or completion callback is admitted

#### Scenario: Handler finishes after cancellation

- **WHEN** cancellation occurs before or during the error handler
- **THEN** `PauseSubscription` stores the failure and later `ClearError()` has no effect
- **AND** `ContinueSubscription` handles the failure without storing it
- **AND** neither result reverses cancellation

#### Scenario: Completion follows a handled failure

- **WHEN** the final fact before a retained boundary fails and the handler returns `ContinueSubscription`
- **THEN** the completion callback runs after the handler returns unless cancellation suppresses it
- **AND** no error clearance or new post is required

#### Scenario: Error handlers replace rather than compose

- **WHEN** a subscription supplies two valid error handler options
- **THEN** only the second handler runs for each callback error

### Requirement: Explicit recovery resumes after the failed entry

A subscription SHALL expose `ClearError()` with no return value. On an errored, non-canceled subscription it SHALL clear the stored error and resume processing at the next entry, without needing a new post. Calling it when no error is stored SHALL have no effect and SHALL NOT pre-clear a later callback failure.

#### Scenario: Recovery skips the failed entry

- **WHEN** an entry's callback fails and `ClearError()` is subsequently called
- **THEN** that entry is not replayed
- **AND** the subscription resumes processing pending later facts and boundaries in order
- **AND** `Error()` returns nil unless a later callback has already failed

#### Scenario: Clearing while a callback is active does not pre-clear a later error

- **WHEN** `ClearError()` is called while no error is stored and the active callback subsequently returns an error
- **THEN** the new error is stored and processing pauses

### Requirement: Cancellation is non-blocking and terminal

A subscription SHALL expose `Cancel()` with no return value. Cancellation SHALL return without waiting for user code, prevent admission of further fact or completion callbacks, and terminate the dispatch goroutine once active user code returns. An already admitted callback can finish. Cancellation SHALL be idempotent and SHALL NOT be reversed by `ClearError()`.

#### Scenario: Cancellation does not wait for a callback

- **WHEN** `Cancel()` is called while a fact callback is active
- **THEN** it returns without waiting for that callback
- **AND** after that callback finishes no later fact or completion callback is admitted

#### Scenario: An idle or errored subscription is canceled

- **WHEN** `Cancel()` is called on a subscription waiting for knowledge or paused by an error
- **THEN** its dispatch goroutine exits without requiring another post or error clearance

#### Scenario: A predicate is active when cancellation occurs

- **WHEN** `Cancel()` returns while a filter is still running
- **THEN** that filter can finish
- **AND** neither its entry's callback nor the completion callback is admitted after cancellation

#### Scenario: Repeated cancellation and error clearance cannot restart delivery

- **WHEN** `Cancel()` is called repeatedly and `ClearError()` is called afterward
- **THEN** no further entries or completion notifications are admitted by that subscription

#### Scenario: Cancellation does not erase a callback failure

- **WHEN** a subscription has stored a callback error and is then canceled
- **THEN** `Error()` still returns that error
- **AND** subsequent `ClearError()` calls have no effect

#### Scenario: Cancellation does not discard knowledge

- **WHEN** a subscription is canceled and a new subscription for the same type is created
- **THEN** the new subscription starts from the complete retained history, not the canceled subscription's cursor

#### Scenario: Cancellation wins the completion admission race

- **WHEN** cancellation occurs before the completion callback is admitted
- **THEN** that callback is suppressed

#### Scenario: Completion was already admitted when cancellation occurred

- **WHEN** `Cancel()` is called after the completion callback has been admitted
- **THEN** cancellation returns without waiting for it
- **AND** that callback can finish even if scheduling delayed entry into user code

### Requirement: Cancelled subscriptions notify after processing stops

The package SHALL expose `AfterCancelation(func()) SubscriptionOption`. If configured, the callback SHALL run exactly once on the subscription worker, outside library locks, on normal cancellation shutdown after all admitted work and resulting error handling finish. `Cancel()` SHALL NOT wait for the notification. Cancellation SHALL NOT itself generate a `WhenComplete` notification.

#### Scenario: Another goroutine cancels an active callback

- **WHEN** another goroutine calls `Cancel()` while a fact callback is blocked and later facts and a source boundary are pending
- **THEN** `Cancel()` returns without waiting for the fact callback
- **AND** the cancellation notification runs only after the fact callback returns
- **AND** the later facts and pending completion callback are not dispatched

#### Scenario: A fact callback cancels its own subscription

- **WHEN** a fact callback calls `Cancel()` through its safely published handle and then returns
- **THEN** the control call returns without waiting for the notification
- **AND** the notification runs after the fact callback returns

#### Scenario: A filter or completion callback is active during cancellation

- **WHEN** cancellation occurs during an admitted filter or `WhenComplete` callback
- **THEN** the cancellation notification waits for that code to return
- **AND** an active filter does not admit its fact callback after cancellation

#### Scenario: An admitted fact fails after cancellation

- **WHEN** an admitted fact callback returns an error after its subscription is canceled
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

### Requirement: Subscription control is safe concurrently and from callbacks

`Cancel()`, `Error()`, and `ClearError()` SHALL be safe for concurrent calls and for invocation from subscription callbacks without library-induced deadlock. Copying a valid `Subscription` handle SHALL refer to the same subscription state rather than create another consumer. Cancellation SHALL take precedence over recovery.

#### Scenario: A participant ends its own work

- **WHEN** a callback calls its subscription's `Cancel()` through a safely published handle and then returns
- **THEN** it does not deadlock
- **AND** no later callback on that subscription runs

#### Scenario: Control races do not restart a canceled participant

- **WHEN** error inspection, error clearance, and cancellation race on copies of one valid handle
- **THEN** operations are data-race-free
- **AND** all copies refer to the same terminally canceled subscription afterward

### Requirement: Subscription behavior is configured with functional options

The package SHALL retain `type SubscriptionOption func(*config)`, `WithFilter[F any](predicate func(F) bool) SubscriptionOption`, and `WhenComplete(callback func(string)) SubscriptionOption`, and expose `WhenCancelled(callback func(string)) SubscriptionOption`. `Subscribe` SHALL apply options in order to a fresh config. The last valid option of each kind SHALL win. `WhenComplete` and `WhenAllSourcesComplete` are one kind; `WhenCancelled` is independent.

#### Scenario: Filtering and completion options are combined

- **WHEN** a subscription supplies both `WithFilter(predicate)` and `WhenComplete(done)`
- **THEN** its fact callback receives only accepted facts
- **AND** its completion callback receives each completed source's name after the subscription processes all earlier facts, including filtered facts, and all earlier fact callbacks have returned successfully or their errors have been handled or cleared

#### Scenario: Repeated filters replace rather than combine

- **WHEN** a subscription supplies two valid filter options
- **THEN** only the second filter is evaluated for each fact

#### Scenario: Repeated completion options replace rather than compose

- **WHEN** a subscription supplies two valid completion options, including either completion option form
- **THEN** only the second completion option governs notifications

#### Scenario: Source cancellation options compose with either completion option

- **WHEN** a subscription supplies two valid `WhenCancelled` options and either completion option in any order
- **THEN** only the second `WhenCancelled` callback is used for source cancellations
- **AND** the configured completion behavior is unchanged

#### Scenario: A nil source cancellation callback is rejected

- **WHEN** an application calls `WhenCancelled(nil)`, even if it intended to replace the option later
- **THEN** the call panics synchronously without starting a worker

#### Scenario: Options are reused across subscriptions

- **WHEN** an option is reused across subscriptions and one subscription supplies a later overriding option
- **THEN** the override affects only that subscription's configuration
- **AND** other subscriptions retain their independently configured behavior

### Requirement: Idle subscriptions wake for facts and boundaries without polling

An active subscription with no pending history SHALL wait without busy-waiting or periodic polling, including when no sources are open. A matching fact or source boundary SHALL make it runnable, including when appending overlaps its transition into waiting.

#### Scenario: Knowledge arrives as a participant becomes idle

- **WHEN** a matching fact is successfully posted while a subscription is transitioning from catching up to waiting
- **THEN** it processes the fact without another post or a polling interval

#### Scenario: A boundary is recorded as a participant becomes idle

- **WHEN** the last source completes or is canceled while a subscription is transitioning from catching up to waiting
- **THEN** it processes the boundary without another post or a polling interval
- **AND** it waits for further history afterward unless canceled

### Requirement: Retained boundaries notify without terminating subscriptions

A subscription SHALL deliver a completion boundary only to its configured completion option and a cancellation boundary only to its optional `WhenCancelled` callback. It SHALL process each boundary once on its worker, outside library locks, after earlier facts and callback errors are processed, unless the subscription is canceled before admission. A source outcome SHALL NOT terminate the subscription; only subscription `Cancel()` SHALL do so.

#### Scenario: Catching up without a boundary is not completion

- **WHEN** a subscription processes every current fact but there is no pending boundary, including when no sources have ever opened
- **THEN** it waits without invoking either source outcome callback

#### Scenario: The final fact callback before a boundary is still active

- **WHEN** either kind of boundary is retained after a fact whose fact callback has not returned
- **THEN** the matching boundary callback waits for that fact callback to return and for any resulting error to be handled or cleared

#### Scenario: Sources reopen before a slow subscriber catches up

- **WHEN** a source completes or is canceled and another source posts before a subscription reaches that boundary
- **THEN** the subscription invokes the matching callback with the terminated source's name at the recorded position before delivering later facts
- **AND** the new source does not suppress the notification

#### Scenario: An idle subscriber observes completion

- **WHEN** a subscription waits without pending facts and a source completes or is canceled
- **THEN** it observes the named boundary without another post or polling
- **AND** it remains available for later facts and boundaries

#### Scenario: An empty source lifetime completes

- **WHEN** a subscription encounters a boundary from an empty source lifetime
- **THEN** its configured callback for that outcome runs once with the source's name without a fact callback
- **AND** separate empty source lifetimes produce separate notifications

#### Scenario: A subscription has no completion callback

- **WHEN** a subscription encounters a boundary for which it has not configured a callback
- **THEN** it processes that boundary without terminating
- **AND** it processes later facts normally until canceled

#### Scenario: Completion does not permit permanent output closure

- **WHEN** a source outcome callback returns without canceling its subscription and a later fact is posted
- **THEN** that subscription remains eligible to deliver the later fact
- **AND** the source outcome does not establish a final no-more-fact guarantee

#### Scenario: A completion callback uses the board or subscription controls

- **WHEN** a source outcome callback posts an allowed fact, queries, subscribes, opens or terminates a source, or invokes subscription controls through safely published handles
- **THEN** those operations do not cause a library-induced deadlock
- **AND** appended history remains available in order after the callback returns unless the subscription was canceled

#### Scenario: A completion callback cancels its own subscription

- **WHEN** a source outcome callback calls its subscription's `Cancel()` through a safely published handle
- **THEN** it can return without a library-induced deadlock
- **AND** no later fact or source outcome callback is admitted
- **AND** subscription cancellation creates no source outcome notification

#### Scenario: Source cancellation is distinct from subscription shutdown

- **WHEN** a subscription with both `WhenCancelled` and `AfterCancelation` observes a source cancellation and is later explicitly canceled
- **THEN** `WhenCancelled` receives the source name at its boundary without shutting down the worker
- **AND** `AfterCancelation` runs only after the subscription itself is canceled and any admitted work finishes

#### Scenario: Subscription cancellation races source cancellation delivery

- **WHEN** a subscription is canceled before a pending `WhenCancelled` callback is admitted
- **THEN** that callback is suppressed
- **AND** if the callback was already admitted, it can finish without blocking the subscription's `Cancel()` call

#### Scenario: A completion callback panics

- **WHEN** user code panics in a source outcome callback
- **THEN** normal Go panic behavior applies without converting that panic to a subscription error

### Requirement: Consumer-selected source completion milestones

The package SHALL expose `WhenAllSourcesComplete(callback func(), names ...string) SubscriptionOption`. A subscription using it SHALL invoke the callback once after it processes a successful completion boundary for every distinct requested name, whether historical or live. Cancellation SHALL NOT satisfy a name. Names identify a subset, not an exhaustive roster, and the callback SHALL NOT terminate the subscription or prevent future facts and sources.

#### Scenario: An expected subset completes

- **WHEN** a subscription expects `static` and `dynamic`, and it processes their completion boundaries in either order
- **THEN** its callback runs once after the second expected boundary
- **AND** other sources need not have terminated or even opened

#### Scenario: Unlisted facts and completions occur

- **WHEN** unlisted sources post facts or terminate before or after the expected subset completes
- **THEN** their facts remain eligible for ordinary delivery
- **AND** their outcomes do not satisfy missing expected names or cause an additional milestone

#### Scenario: A late subscription replays source completions

- **WHEN** some or all expected completion boundaries were retained before subscription
- **THEN** the subscription counts them while processing history in order
- **AND** fires once when the last expected completion is reached without requiring a new post

#### Scenario: A requested source never completes

- **WHEN** any requested name has no processed completion boundary
- **THEN** the milestone callback does not run

#### Scenario: A requested source is canceled

- **WHEN** a live or replaying subscription reaches a cancellation boundary for a requested name
- **THEN** its milestone callback never runs, even if all other watched sources complete
- **AND** its `WhenCancelled` callback, if configured, receives that name in order
- **AND** the subscription remains active

#### Scenario: Duplicate names in the requested set

- **WHEN** the same source name occurs more than once in the requested names
- **THEN** one completion for that name satisfies all its occurrences

#### Scenario: Earlier fact processing is paused

- **WHEN** an earlier fact callback has an unhandled error while expected boundaries are pending
- **THEN** the milestone waits until processing resumes and all expected completions are processed

#### Scenario: Cancellation precedes milestone admission

- **WHEN** the subscription is canceled before its milestone callback is admitted
- **THEN** the callback is suppressed

#### Scenario: An option is reused

- **WHEN** the same `WhenAllSourcesComplete` option is applied to two subscriptions
- **THEN** each subscription tracks its expected completions independently and can invoke its callback once

#### Scenario: Invalid milestone configuration

- **WHEN** `WhenAllSourcesComplete` is supplied a nil callback, no names, or an empty name
- **THEN** it panics synchronously without starting a subscription worker
