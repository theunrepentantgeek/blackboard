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

- **WHEN** an application posts, subscribes, queries, or opens a source using a nil or zero-value board
- **THEN** the operation panics on the calling goroutine before registering a source, starting any subscription worker, or invoking a query predicate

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

The board SHALL retain every posted fact and completion boundary in memory for its lifetime, independently of subscriber presence or progress. Consumption, filtering, errors, source closure, and cancellation SHALL NOT remove history. The library SHALL NOT persist history or impose an eviction policy or retention cap.

#### Scenario: Knowledge predates every participant

- **WHEN** facts and boundaries are recorded before any subscriptions exist and a subscription is later created
- **THEN** the complete fact and boundary sequence for its exact type is available in append order

#### Scenario: Existing consumption does not exhaust knowledge

- **WHEN** one subscription has processed all facts and boundaries and another subscription for the same type is created
- **THEN** the new subscription can process the complete history independently

#### Scenario: A cause is not persisted

- **WHEN** a new process or a newly constructed board is used for another cause
- **THEN** it starts without the original board's facts, boundaries, or source registrations

### Requirement: Concurrent append ordering

The board SHALL support concurrent direct and source posting, source opening and closure, and subscription creation without data races or lost accepted facts or boundaries. Each exact type SHALL have one append order shared by its subscriptions. Non-overlapping successful posts SHALL preserve call order; overlapping operations SHALL have one consistent order. No cross-type delivery order SHALL be guaranteed.

#### Scenario: Concurrent participants contribute knowledge

- **WHEN** multiple goroutines successfully post messages of the same type concurrently
- **THEN** every successful post contributes one retained fact
- **AND** all unfiltered, non-canceled subscriptions processing those facts successfully observe the same order

#### Scenario: Sequential contributions preserve order

- **WHEN** a successful post returns before a second successful post of the same type begins
- **THEN** every subscription processing both facts observes the first before the second

#### Scenario: A post races with completion

- **WHEN** `source.Post` and `source.Close` overlap
- **THEN** the post either succeeds before closure or returns an error matching `ErrSourceClosed` without appending
- **AND** an accepted fact precedes any boundary recorded by that closure

#### Scenario: Opening overlaps the final source closure

- **WHEN** a fresh source opens concurrently with closure of the previous last source
- **THEN** opening first keeps the source count above zero and records no boundary for that close
- **AND** closing first records one boundary before the fresh source can post

#### Scenario: Direct posting overlaps source registration or closure

- **WHEN** a direct post overlaps opening or closing a source of its exact type
- **THEN** it succeeds only if no source is open at its position in the shared operation order
- **AND** rejection returns an error matching `ErrSourcesOpen` without appending

### Requirement: Posting does not execute participant work

Direct and source posting SHALL NOT invoke subscription callbacks or filters on the posting goroutine, or wait for their completion. A slow, errored, or canceled subscription SHALL NOT prevent knowledge from being appended or made available to other subscriptions.

#### Scenario: A participant is blocked

- **WHEN** one subscription's callback is blocked and another message is successfully posted through the board or an open source
- **THEN** the post can return without that callback completing
- **AND** other active subscriptions can process the new fact independently

### Requirement: Completion does not execute or wait for participant work

Source opening and closure SHALL NOT invoke user filters, message callbacks, or completion callbacks on the calling goroutine or wait for their completion. A blocked or errored subscription SHALL NOT prevent recording a boundary or independent subscriptions from observing it.

#### Scenario: A participant is blocked during completion

- **WHEN** a subscription's message callback is blocked and the last source for its type closes
- **THEN** `Close()` returns without waiting for that callback
- **AND** independent subscriptions can process the boundary

### Requirement: Synchronous exact-type history queries

The board SHALL expose `Query[T any](predicate func(T) bool) []T`. It SHALL synchronously return every candidate fact accepted by the predicate from the retained history of the exact type `T` on that board, in append order and preserving duplicates. Boundaries SHALL NOT be returned or passed to predicates. Querying SHALL NOT resolve latest versions or deduplicate knowledge.

#### Scenario: Matching entries retain order and multiplicity

- **WHEN** the history for `int` contains facts `3, 2, 3, 4` and a query accepts odd values
- **THEN** the result is `3, 3`, in that order

#### Scenario: Exact types and board boundaries are respected

- **WHEN** boards contain entries posted under `string`, a defined string type, and `any`, and one board is queried for `string`
- **THEN** only facts posted under `string` on that board are candidates
- **AND** concrete string values posted under `any` are not included

#### Scenario: Nil values are valid query candidates

- **WHEN** a queried exact type's history includes a nil interface or typed nil pointer
- **THEN** the predicate receives that nil value as posted
- **AND** the result includes it if the predicate accepts it

#### Scenario: No entries match

- **WHEN** the requested type has no retained facts or its predicate rejects every candidate
- **THEN** the query returns a slice of length zero

#### Scenario: Boundaries are not query candidates

- **WHEN** a history contains facts and multiple completion boundaries and a query accepts every candidate
- **THEN** it returns only the facts in append order
- **AND** the predicate runs once per fact and never for a boundary

### Requirement: Queries capture a fixed candidate snapshot

Each query SHALL capture one consistent snapshot of its exact type's retained facts during the call, before predicate evaluation. Querying SHALL be safe concurrently with posting, source opening and closure, other queries, and subscription operations. Facts accepted before the call begins SHALL be candidates; facts accepted after the snapshot SHALL NOT be candidates.

#### Scenario: Posting overlaps snapshot capture

- **WHEN** a post of the queried type overlaps snapshot capture
- **THEN** its fact is either included once in append order or excluded, consistently with the snapshot boundary

#### Scenario: Posting during filtering does not extend the query

- **WHEN** a query's first predicate invocation is blocked and another fact of the same type is posted
- **THEN** posting can finish before that predicate is released
- **AND** the query excludes the new fact when filtering resumes
- **AND** a later accepting query includes the fact

### Requirement: Query predicates run synchronously outside library locks

A query SHALL evaluate its predicate on the calling goroutine, once per candidate fact in append order, without holding library locks. Query SHALL NOT start a subscription worker or wait for subscription callbacks. Predicate calls within one query SHALL be serial. Panics from a predicate SHALL propagate normally without recovery or conversion to an error result.

#### Scenario: A predicate posts to its own type

- **WHEN** a predicate posts a new fact of the queried type through an open source or through the board when no source is open
- **THEN** the post can finish without a library-induced deadlock
- **AND** the new fact does not become a candidate in that query

#### Scenario: A predicate queries or completes its own type

- **WHEN** a predicate performs a nested query with a terminating predicate or opens or closes a source for the queried type
- **THEN** the operation can finish without a library-induced deadlock
- **AND** the outer query continues evaluating its original candidate facts

#### Scenario: A subscription queries the board

- **WHEN** a subscription callback queries its own message type
- **THEN** the query can finish without a library-induced deadlock
- **AND** its candidates include the fact whose callback is running

#### Scenario: A predicate panics

- **WHEN** a query predicate panics
- **THEN** the panic propagates on the calling goroutine
- **AND** the query does not invoke its predicate on subsequent candidates
- **AND** no library lock remains held by that query

### Requirement: Query predicates must be provided

A nil query predicate SHALL cause a synchronous panic before any predicate execution, including when the type has no retained entries. Callers requesting all candidates SHALL supply an accepting predicate.

#### Scenario: A nil predicate is supplied

- **WHEN** a caller queries an empty or populated type using a nil predicate
- **THEN** Query panics on the calling goroutine instead of returning an empty or unfiltered result

### Requirement: Query result storage is independent and shallow

A query result's slice storage SHALL be independent of retained history and other query results. Candidates and results SHALL use ordinary Go assignment semantics, not deep copies. Referenced data SHALL remain shared, and callers MUST synchronize its mutation. Snapshot membership SHALL NOT imply a frozen snapshot of referenced objects.

#### Scenario: A caller changes the returned slice

- **WHEN** a caller replaces, reorders, or appends elements in a query result
- **THEN** retained entries and existing results from other queries are unchanged

#### Scenario: A posted pointer is returned

- **WHEN** a query accepts a posted pointer
- **THEN** the result contains the original pointer, not a deep copy
- **AND** subsequent synchronized mutations to its pointee are visible through that pointer

### Requirement: Queries preserve history and subscription lifecycles

Querying SHALL NOT remove retained facts or boundaries, advance subscription cursors, or change source accounting. Histories SHALL remain queryable before, during, and after source lifetimes, independently of subscriber progress or errors. Querying an empty type SHALL NOT prevent subsequent posts.

#### Scenario: A completed type is queried

- **WHEN** the last source closes and its history is queried
- **THEN** matching retained facts are returned in append order
- **AND** the query does not prevent direct posts or new sources from contributing later facts

#### Scenario: Repeated queries do not consume knowledge

- **WHEN** an application queries a type repeatedly and later creates an unfiltered subscription
- **THEN** each query can search its complete fact snapshot
- **AND** the subscription can still process the complete fact and boundary history

#### Scenario: A participant is paused or blocked

- **WHEN** a subscription is blocked in its callback or paused by an error and another caller queries its type
- **THEN** the query can finish without waiting for that subscription
- **AND** the query does not clear its error or alter its progress

#### Scenario: Querying an empty open type does not seal it

- **WHEN** an application queries a type with no facts or open sources and then directly posts a fact of that type
- **THEN** the post succeeds and that fact is available to later queries

### Requirement: Independently owned typed sources

The board SHALL expose `Open[T any]() Source[T]`. Each call SHALL synchronously register one independent open source for the exact type `T` on that board. Opening SHALL neither append a fact nor record a completion boundary. Copies of a valid source handle SHALL share one lifetime rather than register additional sources.

#### Scenario: Multiple producers register

- **WHEN** two sources for the same exact type are opened on one board
- **THEN** each source can post facts independently
- **AND** closing only one source does not record a completion boundary

#### Scenario: Sources respect exact types and board isolation

- **WHEN** a source for a defined string type is opened on one board
- **THEN** it does not affect source accounting for `string` or `any` on that board
- **AND** it does not affect the same defined type on another board

#### Scenario: Another source opens after all earlier sources close

- **WHEN** all sources for `T` have closed and `Open[T]()` is called again
- **THEN** a fresh usable source is registered without discarding history or prior boundaries
- **AND** the closed handles remain closed

### Requirement: Typed posting through a source

`Source[T]` SHALL expose `Post(message T) error`. A successful post SHALL return nil and append one fact to its board's exact-type history using ordinary Go assignment, preserving duplicates and referenced data. Posting through a closed source SHALL return an error matching `ErrSourceClosed` through `errors.Is` and SHALL NOT append a fact.

#### Scenario: Sources share one fact history

- **WHEN** two open sources for `T` successfully post facts
- **THEN** queries and subscriptions for `T` observe those facts in the board's shared append order

#### Scenario: Nil and zero values are facts

- **WHEN** a source successfully posts a nil interface, typed nil pointer, or zero value under its exact type
- **THEN** the value is retained as a fact rather than interpreted as a boundary

#### Scenario: Closed source posting fails even after reopening

- **WHEN** a closed source posts a fact, including after another source for its type opens
- **THEN** the call returns an error matching `ErrSourceClosed`
- **AND** neither queries nor subscriptions receive the rejected fact

### Requirement: Source closure is permanent and idempotent

`Source[T]` SHALL expose `Close()` with no return value. It SHALL close only that source and unregister it exactly once. Repeated sequential or concurrent closes, including through handle copies, SHALL have no additional effect. Closing SHALL NOT discard retained history, close other sources, cancel subscriptions, or prevent new sources from opening.

#### Scenario: Copies close the same source

- **WHEN** copies of one source are closed concurrently
- **THEN** that source is unregistered exactly once
- **AND** other sources' registrations remain unchanged

#### Scenario: An old source is closed again during a later lifetime

- **WHEN** a source closes, a fresh source opens, and the old handle is closed again
- **THEN** the fresh source remains registered and usable
- **AND** the repeated close records no additional boundary

### Requirement: Last-source closure records an ordered boundary

Each transition from one open source to zero open sources for an exact type SHALL append exactly one completion boundary to that type's history. A boundary SHALL follow all facts accepted before that transition and precede later facts and boundaries. Reopening SHALL NOT remove or suppress recorded boundaries. Zero sources without such a transition SHALL NOT imply a boundary.

#### Scenario: The final source closes

- **WHEN** the last open source for `T` closes after successful posts
- **THEN** one boundary is retained after those facts
- **AND** existing and future subscriptions can observe that boundary

#### Scenario: An empty source lifetime completes

- **WHEN** a source opens and closes without posting any facts and no other sources for its type are open
- **THEN** one completion boundary is retained

#### Scenario: No source has ever opened

- **WHEN** a board has zero sources for `T`, including after direct posts only
- **THEN** that condition alone records no completion boundary

#### Scenario: A new source opens before a subscriber catches up

- **WHEN** the last source closes and a new source opens and posts before a subscription reaches the recorded boundary
- **THEN** the subscription observes earlier facts, that boundary, and the new fact in that order

### Requirement: Direct posting rejects active sources

The package SHALL expose `ErrSourcesOpen`. `board.Post[T]` SHALL return an error matching it through `errors.Is` without appending whenever any source for `T` is open on that board. With no open sources, direct posting SHALL append normally, including before the first source lifetime and after any boundary. Direct posts SHALL NOT record completion boundaries.

#### Scenario: A direct post conflicts with an open source

- **WHEN** an application calls `board.Post[T]` while one or more sources for `T` are open
- **THEN** the call returns an error matching `ErrSourcesOpen`
- **AND** no rejected fact is retained

#### Scenario: Direct posting resumes when all sources close

- **WHEN** the last source closes and a direct post occurs before another source opens
- **THEN** the post succeeds after the retained boundary
- **AND** the post does not create an additional boundary

#### Scenario: Other types and boards remain independent

- **WHEN** a source for `T` is open on one board and a direct post targets a different exact type or a different board
- **THEN** that source does not cause the post to be rejected

### Requirement: Invalid source use fails synchronously

Operations on a zero-value `Source[T]` SHALL panic synchronously rather than initialize a source, append facts, record boundaries, or silently ignore closure.

#### Scenario: A source was not opened through a board

- **WHEN** `Post` or `Close` is called on a zero-value `Source[T]`
- **THEN** the operation panics on the calling goroutine without changing board state
