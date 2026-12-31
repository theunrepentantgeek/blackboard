# Spec Delta

## MODIFIED Requirements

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
