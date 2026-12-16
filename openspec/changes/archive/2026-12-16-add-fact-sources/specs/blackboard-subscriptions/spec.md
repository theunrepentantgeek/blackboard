# Spec Delta

## MODIFIED Requirements

### Requirement: Typed subscription creation

The board SHALL expose `Subscribe[T any](callback func(T) error, options ...SubscriptionOption) Subscription`, accepting zero or more options. `SubscribeWithFilter` SHALL remain absent. A subscription SHALL process only facts and boundaries retained under the exact type `T`. Subscriptions SHALL be constructed through this method; a zero-value `Subscription` SHALL be invalid.

#### Scenario: Only the requested type is delivered

- **WHEN** a board contains facts and boundaries under two distinct types and a subscription is created for one type
- **THEN** it processes only facts and boundaries retained under the requested type

#### Scenario: No options are supplied

- **WHEN** an application calls `Subscribe(callback)`
- **THEN** it creates an unfiltered subscription with no completion callback
- **AND** it consumes boundaries without terminating and remains active until canceled

### Requirement: Historical and live delivery form one continuous sequence

Each subscription SHALL start at the beginning of its exact type's retained history and continue with future accepted facts and boundaries in append order until cancellation. Historical processing SHALL begin asynchronously without another post. Registration concurrent with posting or source closure SHALL NOT omit or duplicate retained facts or boundaries.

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

- **WHEN** a subscription is created concurrently with the last source for its type closing
- **THEN** it can process the entire retained history, including that boundary, without another post
- **AND** it remains active afterward

#### Scenario: A late subscription replays every historical boundary

- **WHEN** history contains fact `a`, a boundary, fact `b`, and another boundary before a subscription joins
- **THEN** it observes `a`, completion, `b`, and completion in that order
- **AND** boundaries are not collapsed into a single historical catch-up notification
- **AND** historical processing and completion callbacks can begin before `Subscribe` returns

### Requirement: Independent serial asynchronous dispatch

Each subscription SHALL dispatch automatically on its own goroutine and process at most one fact or boundary at a time. Its filters, message callbacks, and completion callbacks SHALL NOT overlap with one another. Different subscriptions SHALL progress independently; no relative callback order across subscriptions SHALL be guaranteed.

#### Scenario: One participant cannot process two entries concurrently

- **WHEN** a subscription's message callback is still processing a fact and another fact or boundary is available
- **THEN** processing of that next entry waits until the callback returns

#### Scenario: Another participant can make progress

- **WHEN** one subscription's callback blocks or returns an error
- **THEN** a different active subscription can continue processing its own facts and boundaries

#### Scenario: A completion callback blocks later facts

- **WHEN** a completion callback is active and a new source posts a fact for the same type
- **THEN** posting and other subscriptions can make progress
- **AND** that subscription does not process the fact until its completion callback returns

### Requirement: Filtered entries advance only their own subscription

A filtered subscription SHALL evaluate its predicate once per examined fact before invoking its message callback. False SHALL skip that callback and advance past the fact; true SHALL pass the same fact to the callback. Boundaries SHALL NOT be passed to or suppressed by filters. Filtering SHALL NOT change retained history or another subscription's progress.

#### Scenario: Historical and live entries use the same filter

- **WHEN** historical and newly posted facts contain both matching and non-matching values
- **THEN** the message callback receives only accepted facts, in append order

#### Scenario: Rejected knowledge remains available to other participants

- **WHEN** one subscription rejects a fact and another unfiltered subscription reads that type's history
- **THEN** the unfiltered subscription receives the fact

#### Scenario: Every fact before a boundary is filtered out

- **WHEN** a subscription rejects every fact preceding a retained boundary
- **THEN** its completion callback still runs once for that boundary
- **AND** its filter is never invoked for the boundary

### Requirement: Callback errors pause processing and remain observable

A subscription SHALL expose `Error() error`. Before failure it SHALL return nil. A non-nil message callback result SHALL become the stored error and pause all later history processing, including filters and boundary notifications, until cleared or canceled. Failure SHALL consume the failing fact and affect only that subscription.

#### Scenario: Failure stops later processing

- **WHEN** a message callback returns a non-nil error for a fact
- **THEN** `Error()` returns that error
- **AND** neither the next fact's filter or callback nor a pending boundary notification runs while the error remains uncleared

#### Scenario: Knowledge continues to accumulate during failure

- **WHEN** additional facts and boundaries are appended while a subscription is paused by an error
- **THEN** they remain available for processing after recovery
- **AND** opening new sources does not discard or collapse pending boundaries

#### Scenario: Failure of the final entry delays completion

- **WHEN** a message callback fails and the last source closes after that fact
- **THEN** `WhenComplete` does not run while the error remains uncleared
- **AND** `ClearError()` permits the subscription to process the boundary without replaying the failed fact or requiring another post

### Requirement: Subscription behavior is configured with functional options

The package SHALL retain `type SubscriptionOption func(*config)` with unexported `config`, `WithFilter[T any](predicate func(T) bool) SubscriptionOption`, and `WhenComplete(callback func()) SubscriptionOption`. `Subscribe` SHALL apply options in order to a fresh config. Filters SHALL evaluate facts once each; `WhenComplete` SHALL configure boundary notifications. The last valid option of each kind SHALL replace earlier values.

#### Scenario: Filtering and completion options are combined

- **WHEN** a subscription supplies both `WithFilter(predicate)` and `WhenComplete(done)`
- **THEN** its message callback receives only accepted facts
- **AND** its completion callback runs at each boundary after all earlier facts have been consumed or filtered and all earlier message callbacks have returned successfully or their errors have been cleared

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

## ADDED Requirements

### Requirement: Idle subscriptions wake for facts and boundaries without polling

An active subscription with no pending history SHALL wait without busy-waiting or periodic polling, including when no sources are open. A matching fact or completion boundary SHALL make it runnable, including when appending overlaps its transition into waiting.

#### Scenario: Knowledge arrives as a participant becomes idle

- **WHEN** a matching fact is successfully posted while the subscription is transitioning from catching up to waiting
- **THEN** it processes the fact without another post or a polling interval

#### Scenario: A boundary is recorded as a participant becomes idle

- **WHEN** the last source closes while a subscription is transitioning from catching up to waiting
- **THEN** it processes the boundary without another post or a polling interval
- **AND** it waits for further history afterward unless canceled

### Requirement: Retained boundaries notify without terminating subscriptions

For each retained boundary a subscription reaches, its optional `WhenComplete` callback SHALL run once, serially on its worker outside library locks, unless canceled before admission. Earlier facts SHALL be consumed or filtered, and earlier callback errors cleared, before notification. Processing SHALL continue after the callback returns; only `Cancel()` SHALL terminate the subscription.

#### Scenario: Catching up without a boundary is not completion

- **WHEN** a subscription consumes every current fact but there is no pending boundary, including when no sources have ever opened
- **THEN** it waits without invoking its completion callback

#### Scenario: The final message callback before a boundary is still active

- **WHEN** a boundary is retained after a fact whose message callback has not returned
- **THEN** the completion callback waits for that message callback to return and for any resulting error to be cleared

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

## REMOVED Requirements

### Requirement: Idle subscriptions wake without polling

**Reason**: The former requirement assumes a permanently sealed type and terminal completion. Waiting must now continue across every retained boundary, including while no sources are open.

**Migration**: Preserve nonpolling wakeups for facts and last-source closure, but keep the subscription available for later source lifetimes until canceled.

### Requirement: Drained completed subscriptions finalize exactly once

**Reason**: A completion boundary ends a producer cohort, not a subscription. Later facts and additional boundaries remain valid.

**Migration**: Treat `WhenComplete` as a repeatable boundary notification, not final cleanup. Retain the subscription handle and call `Cancel()` when the owner no longer wants deliveries. Do not permanently close an output channel merely because one boundary was observed.
