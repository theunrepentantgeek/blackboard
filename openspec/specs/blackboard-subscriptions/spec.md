# blackboard-subscriptions Specification

## Purpose

Let independent participants process a board's accumulated and newly posted knowledge with typed callbacks, filtering, recoverable errors, and explicit lifetime control.

## Requirements

### Requirement: Typed subscription creation

The board SHALL expose `Subscribe[T any](callback func(T) error) Subscription` and `SubscribeWithFilter[T any](callback func(T) error, filter func(T) bool) Subscription`. A subscription SHALL process only entries posted under the exact type argument `T`. Subscriptions SHALL be constructed through these methods; a zero-value `Subscription` SHALL be invalid.

#### Scenario: Only the requested type is delivered

- **WHEN** a board contains messages posted under two distinct types and a subscription is created for one type
- **THEN** its callback receives only entries posted under the requested type

### Requirement: Invalid subscription inputs fail synchronously

Creating a subscription with a nil callback, or passing a nil predicate to `SubscribeWithFilter`, SHALL panic synchronously before starting a worker. Control operations on a zero-value `Subscription` SHALL panic synchronously.

#### Scenario: Participant registration is invalid

- **WHEN** an application supplies a nil callback or explicitly supplies a nil filter
- **THEN** registration panics on the calling goroutine without starting a subscription worker

#### Scenario: A subscription was not constructed through a board

- **WHEN** `Cancel()`, `Error()`, or `ClearError()` is called on a zero-value subscription
- **THEN** the operation panics on the calling goroutine

### Requirement: Historical and live delivery form one continuous sequence

Each subscription SHALL start at the beginning of its type's retained history and continue with future entries in that type's append order. Creating a subscription SHALL make existing entries eligible for asynchronous processing immediately, without requiring another post. Registration concurrent with posting SHALL NOT omit or duplicate an entry.

#### Scenario: Historical delivery requires no new contribution

- **WHEN** messages already exist and a matching subscription is created
- **THEN** the subscription processes those messages without another post
- **AND** subscription creation does not wait for callbacks to finish

#### Scenario: Posting overlaps registration

- **WHEN** a message is posted concurrently with creation of a matching subscription
- **THEN** an unfiltered subscription that remains active and whose callbacks succeed processes the message exactly once

#### Scenario: New knowledge follows historical knowledge

- **WHEN** additional entries arrive while a subscription is processing retained history
- **THEN** it processes the older entries before the newer entries

### Requirement: Independent serial asynchronous dispatch

Each subscription SHALL dispatch automatically on its own goroutine and process at most one entry at a time. Its filter and callback executions SHALL NOT overlap with processing another entry on that subscription. Different subscriptions SHALL progress independently; no relative callback order across subscriptions SHALL be guaranteed.

#### Scenario: One participant cannot process two entries concurrently

- **WHEN** a subscription's callback is still processing one entry and another entry is available
- **THEN** processing of the second entry waits until the first callback returns

#### Scenario: Another participant can make progress

- **WHEN** one subscription's callback blocks or returns an error
- **THEN** a different active subscription can continue processing its own entries

### Requirement: Idle subscriptions wake without polling

A subscription with no pending entries SHALL wait without busy-waiting or periodic polling. A matching post SHALL make it runnable, including when a post overlaps its transition into waiting.

#### Scenario: Knowledge arrives as a participant becomes idle

- **WHEN** a matching entry is posted while the subscription is transitioning from catching up to waiting
- **THEN** the subscription processes that entry without requiring another post or a polling interval

### Requirement: Filtered entries advance only their own subscription

A filtered subscription SHALL evaluate its predicate once per examined entry before invoking its callback. A false result SHALL skip the callback and advance that subscription past the entry. A true result SHALL pass the same entry to the callback. Filtering SHALL NOT change retained history or another subscription's progress.

#### Scenario: Historical and live entries use the same filter

- **WHEN** historical and newly posted entries contain both matching and non-matching values
- **THEN** the callback receives only values accepted by the predicate, in append order

#### Scenario: Rejected knowledge remains available to other participants

- **WHEN** one subscription rejects an entry and another unfiltered subscription reads that type's history
- **THEN** the unfiltered subscription receives the entry

### Requirement: Callback errors pause processing and remain observable

A subscription SHALL expose `Error() error`. Before a callback failure it SHALL return nil. A non-nil callback result SHALL become the subscription's stored error and pause all further entry processing, including filter evaluation, until cleared or canceled. Failure SHALL consume the failing entry and SHALL affect only that subscription.

#### Scenario: Failure stops later processing

- **WHEN** a callback returns a non-nil error for an entry
- **THEN** `Error()` returns that error
- **AND** neither the next entry's filter nor its callback runs while the error remains uncleared

#### Scenario: Knowledge continues to accumulate during failure

- **WHEN** additional messages are posted while a subscription is paused by an error
- **THEN** those entries remain available for processing after recovery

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

A subscription SHALL expose `Cancel()` with no return value. Cancellation SHALL return without waiting for user code, prevent admission of further callbacks, and terminate the dispatch goroutine once any active user code returns. An already admitted callback can finish. Cancellation SHALL be idempotent and SHALL NOT be reversed by `ClearError()`.

#### Scenario: Cancellation does not wait for a callback

- **WHEN** `Cancel()` is called while a callback is active
- **THEN** it returns without waiting for that callback
- **AND** after that callback finishes no later callback begins

#### Scenario: An idle or errored subscription is canceled

- **WHEN** `Cancel()` is called on a subscription waiting for knowledge or paused by an error
- **THEN** its dispatch goroutine exits without requiring another post or error clearance

#### Scenario: A predicate is active when cancellation occurs

- **WHEN** `Cancel()` returns while a filter is still running
- **THEN** that filter can finish
- **AND** its entry's callback is not admitted after cancellation

#### Scenario: Repeated cancellation and error clearance cannot restart delivery

- **WHEN** `Cancel()` is called repeatedly and `ClearError()` is called afterward
- **THEN** no further entries are processed by that subscription

#### Scenario: Cancellation does not erase a callback failure

- **WHEN** a subscription has stored a callback error and is then canceled
- **THEN** `Error()` still returns that error
- **AND** subsequent `ClearError()` calls have no effect

#### Scenario: Cancellation does not discard knowledge

- **WHEN** a subscription is canceled and a new subscription for the same type is created
- **THEN** the new subscription starts from the complete retained history, not the canceled subscription's cursor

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
