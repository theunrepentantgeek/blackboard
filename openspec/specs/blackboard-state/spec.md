# blackboard-state Specification

## Purpose

Provide a cause-scoped, in-memory repository of typed application knowledge that remains available to participants joining at any point in that cause.

## Requirements

### Requirement: Explicit creation and independent causes

The library SHALL provide `NewBlackBoard() *Blackboard` to create an empty, usable board. Each board SHALL own independent state for a single application-defined cause. A zero-value `Blackboard` SHALL be invalid, and a constructed board MUST NOT be copied.

#### Scenario: A new cause starts empty

- **WHEN** an application creates a board and subscribes to a message type
- **THEN** the subscription receives no messages until knowledge of that type is posted to that board

#### Scenario: Separate causes do not share knowledge

- **WHEN** an application posts a message to one board
- **THEN** subscriptions on a different board receive no message from that post

### Requirement: Invalid board use fails synchronously

Operations on a nil or zero-value board SHALL panic synchronously rather than silently initialize a board or ignore the operation.

#### Scenario: Constructor is bypassed

- **WHEN** an application posts, subscribes, or completes a type using a nil or zero-value board
- **THEN** the operation panics on the calling goroutine before starting any subscription worker

### Requirement: Typed posting

The board SHALL expose `Post[T any](message T) error`. A successful call SHALL return nil and append one message under the exact Go type argument `T`. Repeated successful posts of an equal value SHALL remain separate entries. Posting SHALL use Go value-assignment semantics, without deep-copying referenced data.

#### Scenario: A posted message is available after the call returns

- **WHEN** `Post[T]` returns nil and a new subscription for `T` is created
- **THEN** the posted message is available for that subscription's historical delivery

#### Scenario: Defined types remain distinct

- **WHEN** an application successfully posts a value of a defined type whose underlying type is `string`
- **THEN** a subscription to that defined type can receive it
- **AND** a subscription to `string` does not receive it

#### Scenario: Interface type arguments are respected

- **WHEN** a value with concrete type `*Record` is successfully posted with the explicit type argument `any`
- **THEN** the entry belongs to the `any` history, not the `*Record` history
- **AND** a subscription to `any` receives that original pointer value

#### Scenario: Nil values remain valid knowledge

- **WHEN** a nil interface is successfully posted as `any` or a typed nil pointer is successfully posted under its pointer type
- **THEN** a matching subscription receives that nil value without a type assertion failure

#### Scenario: Repeated knowledge is not deduplicated

- **WHEN** the same value is successfully posted twice under the same type
- **THEN** both entries are retained for independent delivery

### Requirement: Cause-lifetime in-memory history

The board SHALL retain every posted entry in memory for its lifetime, independently of subscriber presence or progress. Consumption, filtering, errors, and cancellation SHALL NOT remove history. The library SHALL NOT persist history or impose an eviction policy or retention cap.

#### Scenario: Knowledge predates every participant

- **WHEN** messages are posted before any subscriptions exist and a subscription is later created
- **THEN** all retained messages of its type are available in posting order

#### Scenario: Existing consumption does not exhaust knowledge

- **WHEN** one subscription has processed all messages and another subscription for the same type is created
- **THEN** the new subscription can process the complete history independently

#### Scenario: A cause is not persisted

- **WHEN** a new process or a newly constructed board is used for another cause
- **THEN** it starts without the original board's history

### Requirement: Concurrent append ordering

The board SHALL support concurrent posting, type completion, and subscription creation without data races or lost accepted entries. Each message type SHALL have one append order shared by all subscriptions to that type. Non-overlapping successful posts SHALL preserve call order; overlapping successful posts SHALL be placed in one consistent order. No cross-type delivery order SHALL be guaranteed.

#### Scenario: Concurrent participants contribute knowledge

- **WHEN** multiple goroutines successfully post messages of the same type concurrently
- **THEN** every successful post contributes one retained entry
- **AND** all unfiltered, non-canceled subscriptions that process those entries successfully observe the same order

#### Scenario: Sequential contributions preserve order

- **WHEN** a successful post returns before a second successful post of the same type begins
- **THEN** every subscription processing both entries observes the first before the second

#### Scenario: A post races with completion

- **WHEN** `Post[T]` and `Complete[T]()` overlap
- **THEN** the post either returns nil and contributes an entry before the type is sealed, or returns an error matching `ErrTypeComplete` and contributes no entry
- **AND** all successful posts are available to subscriptions before their completion notification

### Requirement: Posting does not execute participant work

Posting SHALL NOT invoke subscription callbacks or filters on the posting goroutine, or wait for their completion. A slow, errored, or canceled subscription SHALL NOT prevent knowledge from being appended or made available to other subscriptions.

#### Scenario: A participant is blocked

- **WHEN** one subscription's callback is blocked and another message is posted
- **THEN** the post can return without that callback completing
- **AND** other active subscriptions can process the new message independently

### Requirement: Exact-type completion is permanent and idempotent

The board SHALL expose `Complete[T any]()` with no return value. It SHALL permanently seal the exact type argument `T` on that board, including when no entries or subscriptions exist. Repeating completion SHALL have no additional effect. Completion SHALL NOT seal other exact types or the same type on another board, discard retained history, or permit reopening.

#### Scenario: An empty type is completed

- **WHEN** `Complete[T]()` is called before any entries or subscriptions for `T` exist
- **THEN** that type is sealed and subsequent posts of `T` are rejected

#### Scenario: Completion is repeated

- **WHEN** multiple callers complete the same type, sequentially or concurrently
- **THEN** the type remains sealed without an error or panic from repetition
- **AND** subscriptions are not notified more than once each

#### Scenario: Completion respects exact type identity and board boundaries

- **WHEN** one board completes a defined type whose underlying type is `string`
- **THEN** that board can still accept `string` entries
- **AND** another board can still accept entries of the defined type

#### Scenario: Completion preserves replay

- **WHEN** a type with retained entries is completed
- **THEN** those entries remain available in their original order to existing and future subscriptions

### Requirement: Posts to completed types fail explicitly

The package SHALL expose the error sentinel `ErrTypeComplete`. Posting to a sealed type SHALL return a non-nil error for which `errors.Is(err, ErrTypeComplete)` is true and SHALL NOT append the rejected value. Posts beginning after `Complete[T]()` returns SHALL be rejected for that exact type.

#### Scenario: Posting after completion

- **WHEN** an application posts a value under `T` after `Complete[T]()` returns
- **THEN** the call returns an error matching `ErrTypeComplete`
- **AND** neither existing subscriptions nor late replay receive that value

### Requirement: Completion does not execute or wait for participant work

`Complete[T]()` SHALL NOT invoke user filters, message callbacks, or completion callbacks on the calling goroutine or wait for their completion. A blocked or errored subscription SHALL NOT prevent sealing the type or independent subscriptions from completing.

#### Scenario: A participant is blocked during completion

- **WHEN** a subscription's message callback is blocked and its type is completed
- **THEN** `Complete[T]()` returns without waiting for that callback
- **AND** independent subscriptions can drain and complete
