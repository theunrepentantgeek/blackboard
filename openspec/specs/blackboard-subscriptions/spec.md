# blackboard-subscriptions Specification

## Purpose

Let independent participants process a board's accumulated and newly posted knowledge with typed callbacks, filtering, recoverable errors, and explicit lifetime control.

## Requirements

### Requirement: Typed subscription creation

The board SHALL expose `Subscribe[T any](callback func(T) error, options ...SubscriptionOption) Subscription`, accepting zero or more options. `SubscribeWithFilter` SHALL be removed. A subscription SHALL process only entries posted under the exact type argument `T`. Subscriptions SHALL be constructed through this method; a zero-value `Subscription` SHALL be invalid.

#### Scenario: Only the requested type is delivered

- **WHEN** a board contains messages posted under two distinct types and a subscription is created for one type
- **THEN** its callback receives only entries posted under the requested type

#### Scenario: No options are supplied

- **WHEN** an application calls `Subscribe(callback)`
- **THEN** it creates an unfiltered subscription with no completion callback
- **AND** the subscription still terminates after its completed type's history is drained

### Requirement: Invalid subscription inputs fail synchronously

Nil message callbacks, nil options, explicitly nil filter or completion functions, and filters whose argument type differs from `T` SHALL cause a synchronous panic before any worker starts. An invalid supplied option SHALL NOT be hidden by a later replacement. Control operations on a zero-value `Subscription` SHALL panic synchronously.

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

Each subscription SHALL start at the beginning of its type's retained history and continue with future accepted entries in that type's append order until cancellation or drained completion. Existing entries SHALL be eligible for asynchronous processing immediately, without another post. Registration concurrent with posting or completion SHALL NOT omit or duplicate accepted entries.

#### Scenario: Historical delivery requires no new contribution

- **WHEN** messages already exist and a matching subscription is created
- **THEN** the subscription processes those messages without another post
- **AND** subscription creation does not wait for callbacks to finish

#### Scenario: Posting overlaps registration

- **WHEN** a message is successfully posted concurrently with creation of a matching subscription
- **THEN** an unfiltered subscription that remains active and whose callbacks succeed processes the message exactly once

#### Scenario: New knowledge follows historical knowledge

- **WHEN** additional entries are successfully posted while a subscription is processing retained history
- **THEN** it processes the older entries before the newer entries

#### Scenario: Registration overlaps type completion

- **WHEN** a subscription is created concurrently with completion of its type
- **THEN** it can process the entire retained history and complete without another post

### Requirement: Independent serial asynchronous dispatch

Each subscription SHALL dispatch automatically on its own goroutine and process at most one entry at a time. Its filter and callback executions SHALL NOT overlap with processing another entry on that subscription. Different subscriptions SHALL progress independently; no relative callback order across subscriptions SHALL be guaranteed.

#### Scenario: One participant cannot process two entries concurrently

- **WHEN** a subscription's callback is still processing one entry and another entry is available
- **THEN** processing of the second entry waits until the first callback returns

#### Scenario: Another participant can make progress

- **WHEN** one subscription's callback blocks or returns an error
- **THEN** a different active subscription can continue processing its own entries

### Requirement: Idle subscriptions wake without polling

An active subscription with no pending entries whose type remains open SHALL wait without busy-waiting or periodic polling. A matching post or type completion SHALL make it runnable, including when either operation overlaps its transition into waiting.

#### Scenario: Knowledge arrives as a participant becomes idle

- **WHEN** a matching entry is successfully posted while the subscription is transitioning from catching up to waiting
- **THEN** the subscription processes that entry without requiring another post or a polling interval

#### Scenario: A type is sealed as a participant becomes idle

- **WHEN** its type is completed while a subscription is transitioning from catching up to waiting
- **THEN** the subscription observes completion without requiring another post or a polling interval

### Requirement: Filtered entries advance only their own subscription

A filtered subscription SHALL evaluate its predicate once per examined entry before invoking its callback. A false result SHALL skip the callback and advance that subscription past the entry. A true result SHALL pass the same entry to the callback. Filtering SHALL NOT change retained history or another subscription's progress.

#### Scenario: Historical and live entries use the same filter

- **WHEN** historical and newly posted entries contain both matching and non-matching values
- **THEN** the callback receives only values accepted by the predicate, in append order

#### Scenario: Rejected knowledge remains available to other participants

- **WHEN** one subscription rejects an entry and another unfiltered subscription reads that type's history
- **THEN** the unfiltered subscription receives the entry

### Requirement: Callback errors pause processing and remain observable

A subscription SHALL expose `Error() error`. Before a callback failure it SHALL return nil. A non-nil callback result SHALL become the subscription's stored error and pause all further entry processing, including filter evaluation and completion notification, until cleared or canceled. Failure SHALL consume the failing entry and SHALL affect only that subscription.

#### Scenario: Failure stops later processing

- **WHEN** a callback returns a non-nil error for an entry
- **THEN** `Error()` returns that error
- **AND** neither the next entry's filter nor its callback runs while the error remains uncleared

#### Scenario: Knowledge continues to accumulate during failure

- **WHEN** additional messages are successfully posted while a subscription is paused by an error
- **THEN** those entries remain available for processing after recovery

#### Scenario: Failure of the final entry delays completion

- **WHEN** the final message callback fails and its type is completed
- **THEN** `WhenComplete` does not run while the error remains uncleared
- **AND** calling `ClearError()` permits completion without replaying the failed entry or requiring another post

### Requirement: Explicit recovery resumes after the failed entry

A subscription SHALL expose `ClearError()` with no return value. On an errored, non-canceled subscription it SHALL clear the stored error and resume processing at the next entry, without needing a new post. Calling it when no error is stored SHALL have no effect and SHALL NOT pre-clear a later callback failure.

#### Scenario: Recovery skips the failed entry

- **WHEN** an entry's callback fails and `ClearError()` is subsequently called
- **THEN** that entry is not replayed
- **AND** already queued later entries resume processing in order
- **AND** `Error()` returns nil unless a later callback has already failed

#### Scenario: Clearing while a callback is active is not advance acknowledgement

- **WHEN** `ClearError()` is called while no error is stored and the active callback subsequently returns an error
- **THEN** the new error is stored and processing pauses

### Requirement: Cancellation is non-blocking and terminal

A subscription SHALL expose `Cancel()` with no return value. Cancellation SHALL return without waiting for user code, prevent admission of further message or completion callbacks, and terminate the dispatch goroutine once active user code returns. An already admitted callback can finish. Cancellation SHALL be idempotent and SHALL NOT be reversed by `ClearError()`.

#### Scenario: Cancellation does not wait for a callback

- **WHEN** `Cancel()` is called while a message callback is active
- **THEN** it returns without waiting for that callback
- **AND** after that callback finishes no later message or completion callback is admitted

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

The package SHALL define `type SubscriptionOption func(*config)` with unexported `config`, and provide `WithFilter[T any](predicate func(T) bool) SubscriptionOption` and `WhenComplete(callback func()) SubscriptionOption`. `Subscribe` SHALL apply options in order to a fresh config before initializing a subscription. Filtering SHALL retain once-per-entry semantics; the last valid option of each kind SHALL replace earlier values.

#### Scenario: Filtering and completion options are combined

- **WHEN** a subscription supplies both `WithFilter(predicate)` and `WhenComplete(done)`
- **THEN** its message callback receives only accepted entries
- **AND** its completion callback runs after every retained entry has been examined and all admitted message callbacks have returned successfully or their errors have been cleared

#### Scenario: Repeated filters replace rather than combine

- **WHEN** a subscription supplies two valid filter options
- **THEN** only the second filter is evaluated for each entry

#### Scenario: Repeated completion options replace rather than compose

- **WHEN** a subscription supplies two valid completion options
- **THEN** only the second completion function is invoked when the subscription completes

#### Scenario: Options are reused across subscriptions

- **WHEN** an option is reused across subscriptions and one subscription supplies a later overriding option
- **THEN** the override affects only that subscription's configuration
- **AND** other subscriptions retain their independently configured behavior

### Requirement: Drained completed subscriptions finalize exactly once

A subscription SHALL complete only after its exact type is sealed, every retained entry is consumed or filtered out, the last message callback has returned, and no callback error remains uncleared. Unless canceled before admission, its optional completion callback SHALL run exactly once, serially on its worker and outside library locks. The worker SHALL exit afterward, including when no completion callback is configured.

#### Scenario: Catching up is not completion

- **WHEN** a subscription consumes every current entry but its type remains open
- **THEN** it waits for more entries without invoking its completion callback

#### Scenario: The final message callback is still active

- **WHEN** a subscription has claimed its final entry, its type is sealed, and its message callback has not returned
- **THEN** its completion callback waits for that message callback to return

#### Scenario: A subscriber safely closes its output channel

- **WHEN** a subscription forwards accepted entries to an output channel and closes it from its completion callback
- **THEN** no message callback on that subscription executes after the channel is closed
- **AND** the completion callback runs only once

#### Scenario: All entries are filtered out

- **WHEN** a subscription rejects every retained entry and its type is sealed
- **THEN** it invokes its configured completion callback once without any message callback invocation

#### Scenario: An idle subscriber is completed

- **WHEN** a subscription waits without pending entries and its type is completed
- **THEN** it completes without another post or polling

#### Scenario: A late subscriber joins a completed type

- **WHEN** a subscription is created after its type is completed
- **THEN** it asynchronously processes retained history under the same filter and error rules
- **AND** it invokes its configured completion callback once after draining
- **AND** completion can begin before `Subscribe` returns

#### Scenario: A completed type has no entries

- **WHEN** a subscription observes its sealed type's empty history
- **THEN** it asynchronously invokes its configured completion callback once and exits

#### Scenario: A completion callback uses the board or subscription controls

- **WHEN** a completion callback posts another type, subscribes, completes a type, or invokes subscription controls through a safely published handle
- **THEN** those operations do not cause a library-induced deadlock
- **AND** they cannot restart the completed subscription

#### Scenario: A completion callback panics

- **WHEN** user code panics in a completion callback
- **THEN** normal Go panic behavior applies without converting that panic to a subscription error
