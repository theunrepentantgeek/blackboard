# Spec Delta

## ADDED Requirements

### Requirement: Consumer-selected source completion milestones

The package SHALL expose `WhenAllSourcesComplete(callback func(), names ...string) SubscriptionOption`. A subscription using it SHALL invoke the callback once after it processes the completion boundary for every distinct requested name, whether historical or live. Names identify a subset, not an exhaustive roster, and the callback SHALL NOT terminate the subscription or prevent future facts and sources.

#### Scenario: An expected subset completes

- **WHEN** a subscription expects `static` and `dynamic`, and it processes their named boundaries in either order
- **THEN** its callback runs once after the second expected boundary
- **AND** other sources need not have closed or even opened

#### Scenario: Unlisted facts and completions occur

- **WHEN** unlisted sources post facts or close before or after the expected subset completes
- **THEN** their facts remain eligible for ordinary delivery
- **AND** their completions do not satisfy missing expected names or cause an additional milestone

#### Scenario: A late subscription replays source completions

- **WHEN** some or all expected named boundaries were retained before subscription
- **THEN** the subscription counts them while processing history in order
- **AND** fires once when the last expected boundary is reached without requiring a new post

#### Scenario: A requested source never completes

- **WHEN** any requested name has no processed completion boundary
- **THEN** the milestone callback does not run

#### Scenario: Duplicate names in the requested set

- **WHEN** the same source name occurs more than once in the requested names
- **THEN** one completion for that name satisfies all its occurrences

#### Scenario: Earlier fact processing is paused

- **WHEN** an earlier fact callback has an unhandled error while expected boundaries are pending
- **THEN** the milestone waits until processing resumes and all expected boundaries are processed

#### Scenario: Cancellation precedes milestone admission

- **WHEN** the subscription is canceled before its milestone callback is admitted
- **THEN** the callback is suppressed

#### Scenario: An option is reused

- **WHEN** the same `WhenAllSourcesComplete` option is applied to two subscriptions
- **THEN** each subscription tracks its expected completions independently and can invoke its callback once

#### Scenario: Invalid milestone configuration

- **WHEN** `WhenAllSourcesComplete` is supplied a nil callback, no names, or an empty name
- **THEN** it panics synchronously without starting a subscription worker

## MODIFIED Requirements

### Requirement: Subscription behavior is configured with functional options

The package SHALL retain `type SubscriptionOption func(*config)` with unexported `config`, `WithFilter[F any](predicate func(F) bool) SubscriptionOption`, and `WhenComplete(callback func(string)) SubscriptionOption`. `Subscribe` SHALL apply options in order to a fresh config. Filters SHALL evaluate facts once each; `WhenComplete` configures named notifications. `WhenAllSourcesComplete` is an alternative of the same kind. The last valid option of each kind SHALL win.

#### Scenario: Filtering and completion options are combined

- **WHEN** a subscription supplies both `WithFilter(predicate)` and `WhenComplete(done)`
- **THEN** its fact callback receives only accepted facts
- **AND** its completion callback receives each boundary's source name after the subscription processes all earlier facts, including filtered facts, and all earlier fact callbacks have returned successfully or their errors have been handled or cleared

#### Scenario: Repeated filters replace rather than combine

- **WHEN** a subscription supplies two valid filter options
- **THEN** only the second filter is evaluated for each fact

#### Scenario: Repeated completion options replace rather than compose

- **WHEN** a subscription supplies two valid completion options, including either completion option form
- **THEN** only the second completion option governs notifications

#### Scenario: Options are reused across subscriptions

- **WHEN** an option is reused across subscriptions and one subscription supplies a later overriding option
- **THEN** the override affects only that subscription's configuration
- **AND** other subscriptions retain their independently configured behavior

### Requirement: Retained boundaries notify without terminating subscriptions

For each retained named boundary a subscription reaches, its optional `WhenComplete` callback SHALL receive that source's name once, serially on its worker outside library locks, unless canceled before admission. Before notification, the subscription SHALL process earlier facts, including filtered facts, and earlier callback errors SHALL be handled or cleared. Processing SHALL continue after the callback returns; only `Cancel()` SHALL terminate the subscription.

#### Scenario: Catching up without a boundary is not completion

- **WHEN** a subscription processes every current fact but there is no pending boundary, including when no sources have ever opened
- **THEN** it waits without invoking its completion callback

#### Scenario: The final fact callback before a boundary is still active

- **WHEN** a boundary is retained after a fact whose fact callback has not returned
- **THEN** the completion callback waits for that fact callback to return and for any resulting error to be handled or cleared

#### Scenario: Sources reopen before a slow subscriber catches up

- **WHEN** a source closes and another source posts before a subscription reaches that boundary
- **THEN** the subscription invokes completion with the closed source's name at the recorded position before delivering later facts
- **AND** the new source does not suppress the notification

#### Scenario: An idle subscriber observes completion

- **WHEN** a subscription waits without pending facts and a source closes
- **THEN** it observes the named boundary without another post or polling
- **AND** it remains available for later facts and boundaries

#### Scenario: An empty source lifetime completes

- **WHEN** a subscription encounters a boundary from an empty source lifetime
- **THEN** its completion callback runs once with that source's name without a fact callback
- **AND** separate empty source lifetimes produce separate notifications

#### Scenario: A subscription has no completion callback

- **WHEN** a subscription without a completion option encounters one or more boundaries
- **THEN** it processes those boundaries without terminating
- **AND** it processes later facts normally until canceled

#### Scenario: Completion does not permit permanent output closure

- **WHEN** a completion callback returns without canceling its subscription and a later fact is posted
- **THEN** that subscription remains eligible to deliver the later fact
- **AND** the completion callback does not establish a final no-more-fact guarantee

#### Scenario: A completion callback uses the board or subscription controls

- **WHEN** a completion callback posts an allowed fact, queries, subscribes, opens or closes a source, or invokes subscription controls through safely published handles
- **THEN** those operations do not cause a library-induced deadlock
- **AND** appended history remains available in order after the callback returns unless the subscription was canceled

#### Scenario: A completion callback cancels its own subscription

- **WHEN** a completion callback calls its subscription's `Cancel()` through a safely published handle
- **THEN** it can return without a library-induced deadlock
- **AND** no later fact or boundary callback is admitted
- **AND** cancellation creates no extra completion notification

#### Scenario: A completion callback panics

- **WHEN** user code panics in a completion callback
- **THEN** normal Go panic behavior applies without converting that panic to a subscription error
