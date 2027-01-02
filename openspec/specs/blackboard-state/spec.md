# blackboard-state Specification

## Purpose

Provide a cause-scoped, in-memory repository of typed application knowledge that remains available to participants joining at any point in that cause.

## Requirements

### Requirement: Explicit creation and independent causes

The library SHALL provide `NewBlackBoard() *Blackboard` to create an empty, usable board. Each board SHALL own independent state for a single application-defined cause. A zero-value `Blackboard` SHALL be invalid, and a constructed board MUST NOT be copied.

#### Scenario: A new cause starts empty

- **WHEN** an application creates a board and subscribes to a fact type
- **THEN** the subscription receives no facts until knowledge of that type is posted to that board

#### Scenario: Separate causes do not share knowledge

- **WHEN** an application posts a fact to one board
- **THEN** subscriptions on a different board receive no fact from that post

### Requirement: Invalid board use fails synchronously

Operations on a nil or zero-value board SHALL panic synchronously rather than silently initialize a board or ignore the operation.

#### Scenario: Constructor is bypassed

- **WHEN** an application posts, subscribes, queries, or opens a source using a nil or zero-value board
- **THEN** the operation panics on the calling goroutine before registering a source, starting any subscription worker, or invoking a query predicate

### Requirement: Typed posting

The board SHALL expose `Post[F any](fact F)` with no return value. A call that returns normally SHALL append one fact under the exact Go type argument `F`. Repeated successful posts of an equal value SHALL remain separate entries. Posting SHALL use Go value-assignment semantics, without deep-copying referenced data.

#### Scenario: A posted fact is available after the call returns

- **WHEN** `Post[F]` returns normally and a new subscription for `F` is created
- **THEN** the posted fact is available for that subscription's historical delivery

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

The board SHALL retain every posted fact and every source completion or cancellation boundary in memory for its lifetime, independently of subscriber presence or progress. Consumption, filtering, errors, source termination, and subscription cancellation SHALL NOT remove history. The library SHALL NOT persist history or impose an eviction policy or retention cap.

#### Scenario: Knowledge predates every participant

- **WHEN** facts and boundaries are recorded before any subscriptions exist and a subscription is later created
- **THEN** the complete fact and boundary sequence for its exact type is available in append order

#### Scenario: Existing processing does not exhaust knowledge

- **WHEN** one subscription has processed all facts and boundaries and another subscription for the same type is created
- **THEN** the new subscription can process the complete history independently

#### Scenario: A cause is not persisted

- **WHEN** a new process or a newly constructed board is used for another cause
- **THEN** it starts without the original board's facts, boundaries, or source registrations

### Requirement: Concurrent append ordering

The board SHALL support concurrent direct and source posting, source opening and termination, and subscription creation without data races or lost accepted facts or boundaries. Each exact type SHALL have one append order shared by its subscriptions. Non-overlapping successful posts SHALL preserve call order; overlapping operations SHALL have one consistent order. No cross-type delivery order SHALL be guaranteed.

#### Scenario: Concurrent participants contribute knowledge

- **WHEN** multiple goroutines successfully post facts of the same type concurrently
- **THEN** every successful post contributes one retained fact
- **AND** all unfiltered, non-canceled subscriptions processing those facts successfully observe the same order

#### Scenario: Sequential contributions preserve order

- **WHEN** a successful post returns before a second successful post of the same type begins
- **THEN** every subscription processing both facts observes the first before the second

#### Scenario: A post races with completion

- **WHEN** `source.Post` overlaps `source.Complete` or `source.Cancel` on the same source
- **THEN** a post ordered before termination appends its fact before the terminal boundary and returns normally
- **AND** a post ordered after termination panics with `ErrSourceClosed` on the posting goroutine without appending

#### Scenario: Opening overlaps the final source closure

- **WHEN** a fresh named source opens concurrently with termination of another source
- **THEN** the terminating source records its own boundary regardless of which operation occurs first
- **AND** accepted posts and boundaries appear in their shared append order

#### Scenario: Direct posting overlaps source registration or closure

- **WHEN** a direct post overlaps opening or terminating a source of its exact type
- **THEN** it succeeds only if no source has been registered at its position in the shared operation order
- **AND** a rejected post panics with `ErrSourcesOpen` on the posting goroutine without appending

### Requirement: Posting does not execute participant work

Direct and source posting SHALL NOT invoke subscription callbacks or filters on the posting goroutine, or wait for their completion. A slow, errored, or canceled subscription SHALL NOT prevent knowledge from being appended or made available to other subscriptions.

#### Scenario: A participant is blocked

- **WHEN** one subscription's callback is blocked and another fact is successfully posted through the board or an open source
- **THEN** the post can return without that callback completing
- **AND** other active subscriptions can process the new fact independently

### Requirement: Completion does not execute or wait for participant work

Source opening, completion, and cancellation SHALL NOT invoke user filters or subscription callbacks on the calling goroutine or wait for their completion. A blocked or errored subscription SHALL NOT prevent recording a boundary or independent subscriptions from observing it.

#### Scenario: A participant is blocked during completion

- **WHEN** a subscription's fact callback is blocked and a source for its type completes or is canceled
- **THEN** `Complete()` or `Cancel()` returns without waiting for that callback
- **AND** independent subscriptions can process the boundary

### Requirement: Synchronous exact-type history queries

The board SHALL expose `Query[F any](predicate func(F) bool) []F`. It SHALL synchronously return every candidate fact accepted by the predicate from the retained history of the exact type `F` on that board, in append order and preserving duplicates. Boundaries SHALL NOT be returned or passed to predicates. Querying SHALL NOT resolve latest versions or deduplicate knowledge.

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

- **WHEN** a history contains facts and both completion and cancellation boundaries and a query accepts every candidate
- **THEN** it returns only the facts in append order, including facts from canceled sources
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

- **WHEN** a predicate posts a new fact of the queried type through an open source or through the board before any source is registered
- **THEN** the post can finish without a library-induced deadlock
- **AND** the new fact does not become a candidate in that query

#### Scenario: A predicate queries or completes its own type

- **WHEN** a predicate performs a nested query with a terminating predicate or opens or closes a source for the queried type
- **THEN** the operation can finish without a library-induced deadlock
- **AND** the outer query continues evaluating its original candidate facts

#### Scenario: A subscription queries the board

- **WHEN** a subscription callback queries its own fact type
- **THEN** the query can finish without a library-induced deadlock
- **AND** its candidates include the fact whose callback is running

#### Scenario: A predicate panics

- **WHEN** a predicate panics
- **THEN** the panic propagates on the calling goroutine
- **AND** the query does not invoke its predicate on subsequent candidates
- **AND** no library lock remains held by that query

### Requirement: Query predicates must be provided

A nil query predicate SHALL cause a synchronous panic before any predicate execution, including when the type has no retained entries. Callers using `Query` to request all candidates SHALL supply an accepting predicate.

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

- **WHEN** a source closes and its history is queried
- **THEN** matching retained facts are returned in append order
- **AND** the query does not prevent new uniquely named sources from contributing later facts

#### Scenario: Repeated queries do not consume knowledge

- **WHEN** an application queries a type repeatedly and later creates an unfiltered subscription
- **THEN** each query can search its complete fact snapshot
- **AND** the subscription can still process the complete fact and boundary history

#### Scenario: A participant is paused or blocked

- **WHEN** a subscription is blocked in its callback or paused by an error and another caller queries its type
- **THEN** the query can finish without waiting for that subscription
- **AND** the query does not clear its error or alter its progress

#### Scenario: Querying an empty open type does not seal it

- **WHEN** an application queries a type with no facts or registered sources and then directly posts a fact of that type
- **THEN** the post succeeds and that fact is available to later queries

### Requirement: Synchronous unfiltered exact-type history snapshots

The board SHALL expose `All[F any]() []F`, which synchronously returns all retained facts of exact type `F` on that board from one consistent snapshot. `All` SHALL preserve append order and duplicates, omit completion boundaries, and use the same snapshot membership, concurrency, result storage, and lifecycle guarantees as `Query`, without a predicate. A nil or zero-value board SHALL panic synchronously.

#### Scenario: Facts span source lifetimes

- **WHEN** one source for `int` posts `3, 2` and closes, another posts `3, 0` and stays open, and a caller invokes `All[int]()`
- **THEN** the call returns `[]int{3, 2, 3, 0}` without waiting for the open source to close

#### Scenario: Only the requested type and board are read

- **WHEN** a board retains a fact under `string` and the facts `"interface", nil` under `any`, another board retains a fact under `any`, and a caller invokes `All[any]()` on the first board
- **THEN** the result is `[]any{"interface", nil}`

#### Scenario: The requested type is empty

- **WHEN** a caller invokes `All[F]()` on a board with no retained facts or registered sources for `F`
- **THEN** the result has length zero
- **AND** a subsequent direct post of `F` can succeed and appear in a later snapshot

#### Scenario: A post overlaps the read

- **WHEN** a successful post of `F` overlaps `All[F]()`
- **THEN** the result includes every `F` fact accepted before the read began
- **AND** the overlapping fact appears exactly once in append order if accepted before the snapshot, and otherwise is excluded

#### Scenario: The caller edits the returned slice

- **WHEN** a caller replaces a retained pointer in one `All` result
- **THEN** other results and later reads still contain the original pointer
- **AND** the pointed-to value is shared, not copied

#### Scenario: The board is invalid

- **WHEN** a caller invokes `All[F]()` on a nil or zero-value board
- **THEN** it panics on the calling goroutine

### Requirement: Independently owned typed sources

The board SHALL expose named source registration for the exact type `F` on that board. Each source name MUST be non-empty and unique for that exact type and board for the board's lifetime, including after closure. Duplicate or empty names SHALL be rejected synchronously without registering a source. Opening SHALL neither append a fact nor record a completion boundary. Copies of a valid source handle SHALL share one lifetime.

#### Scenario: Multiple producers register

- **WHEN** two differently named sources for the same exact type are opened on one board
- **THEN** each source can post facts independently
- **AND** closing either source records its own named boundary

#### Scenario: Sources respect exact types and board isolation

- **WHEN** a named source for a defined string type is opened on one board
- **THEN** the same name can be registered for `string` or `any` on that board
- **AND** it can also be registered for the defined type on another board

#### Scenario: Another source opens after all earlier sources close

- **WHEN** all sources for `F` have closed and a fresh name is registered for `F`
- **THEN** a fresh usable source is registered without discarding history or prior boundaries
- **AND** the closed handles remain closed

#### Scenario: Source names are never reused for a type

- **WHEN** the same name is registered again for the same board and exact type, whether its original source is open or closed
- **THEN** the second registration is rejected without changing history or source state

#### Scenario: An anonymous source is requested

- **WHEN** an application attempts to register a source with an empty name
- **THEN** registration is rejected without changing history or source state

#### Scenario: Registrations race for one name

- **WHEN** concurrent registrations request the same name for one board and exact type
- **THEN** exactly one succeeds and all others are rejected

### Requirement: Standalone sources reject connector-claimed names

Source registration SHALL reject a name claimed by a connector on that board, for every exact type, including types the connector has not used and after the connector has ended. Rejection SHALL return an error matching `ErrSourceNameInUse` without registering a source or changing history. Names not claimed when registration occurs SHALL remain available under the existing uniqueness rules.

#### Scenario: A connector has claimed the name

- **WHEN** a connector named `scanner` has been opened on a board and a standalone source named `scanner` is registered for any exact type on that board
- **THEN** registration returns an error matching `ErrSourceNameInUse` without changing history or source state

#### Scenario: The claiming connector has ended

- **WHEN** connector `scanner` has completed and a standalone source named `scanner` is registered on that board
- **THEN** registration returns an error matching `ErrSourceNameInUse`

#### Scenario: No connector is in use

- **WHEN** no connector has been opened on a board
- **THEN** source registration accepts and rejects names exactly as it did before connectors existed

#### Scenario: Registration races with a claim

- **WHEN** a standalone registration of `scanner` for `F` overlaps `OpenConnector("scanner")` on one board
- **THEN** exactly one open succeeds and the other returns an error matching `ErrSourceNameInUse`

### Requirement: Typed posting through a source

`Source[F]` SHALL expose `Post(fact F)` with no return value. A call that returns normally SHALL append one fact to its board's exact-type history using ordinary Go assignment, preserving duplicates and referenced data. Posting through a source closed by `Complete` or `Cancel` SHALL panic synchronously with the exported `ErrSourceClosed` value without appending a fact.

#### Scenario: Sources share one fact history

- **WHEN** two open sources for `F` successfully post facts
- **THEN** queries and subscriptions for `F` observe those facts in the board's shared append order

#### Scenario: Nil and zero values are facts

- **WHEN** a source successfully posts a nil interface, typed nil pointer, or zero value under its exact type
- **THEN** the value is retained as a fact rather than interpreted as a boundary

#### Scenario: Closed source posting fails even after reopening

- **WHEN** a closed source posts a fact, including after another source for its type opens
- **THEN** the call panics on the calling goroutine with `ErrSourceClosed`
- **AND** neither queries nor subscriptions receive the rejected fact

### Requirement: Source closure is permanent and idempotent

`Source[F]` SHALL expose `Complete()` for success and `Cancel()` for ending without declaring success, both with no return value. It SHALL NOT expose `Close()`. The first terminal operation SHALL close only that source. Later calls to either method SHALL have no effect, even through handle copies. Termination SHALL NOT discard retained history, release the name for reuse, close other sources, cancel subscriptions, or prevent new differently named sources from opening.

#### Scenario: Copies close the same source

- **WHEN** concurrent calls to `Complete()` or `Cancel()` race through copies of one source
- **THEN** exactly one wins and determines its sole retained terminal outcome
- **AND** other sources remain unchanged

#### Scenario: Cleanup runs after success or on an early exit

- **WHEN** an owner defers `source.Cancel()` and calls `source.Complete()` before returning successfully
- **THEN** the later cancellation has no effect and only completion is retained
- **AND** if an owner instead returns without completing, the deferred call records cancellation only

#### Scenario: An old source is closed again during a later lifetime

- **WHEN** a source terminates, a fresh differently named source opens, and either terminal method is called again on the old handle
- **THEN** the fresh source remains registered and usable
- **AND** the repeated call records no additional boundary

### Requirement: Each named source closure records an ordered boundary

The first terminal operation on each source SHALL append exactly one named boundary to its exact-type history: completion for `Complete()`, cancellation for `Cancel()`. The boundary SHALL be recorded regardless of other open sources and follow all facts accepted before termination and precede later facts and boundaries. No boundary SHALL be inferred merely from having zero open sources.

#### Scenario: One source closes while another remains open

- **WHEN** source `static` terminates while source `dynamic` for the same type remains open
- **THEN** a boundary named `static` with the corresponding outcome is retained
- **AND** `dynamic` remains able to post and eventually records its own boundary

#### Scenario: An empty source completes

- **WHEN** a source completes or is canceled without posting any facts
- **THEN** one boundary with its name and the corresponding outcome is retained

#### Scenario: A new source opens before a subscriber catches up

- **WHEN** a source terminates and a different named source opens and posts before a subscription reaches the recorded boundary
- **THEN** the subscription observes earlier facts, the named boundary, and the new fact in that order

#### Scenario: No source has ever opened

- **WHEN** no source has been registered for a type, including after direct posts only
- **THEN** that condition alone records no source boundary

### Requirement: Direct posting rejects registered sources

Direct `board.Post[F]` SHALL panic synchronously with the exported `ErrSourcesOpen` value without appending once any source for `F` has been successfully registered on that board, including after all sources terminate. Before the first registration, direct posting SHALL append normally and SHALL NOT record completion or cancellation boundaries.

#### Scenario: A direct post conflicts with an open source

- **WHEN** an application calls `board.Post[F]` after a source for `F` has opened
- **THEN** the call panics on the calling goroutine with `ErrSourcesOpen`
- **AND** no rejected fact is retained

#### Scenario: Direct posting remains blocked after closure

- **WHEN** all registered sources for `F` have terminated and an application directly posts `F`
- **THEN** the call panics on the calling goroutine with `ErrSourcesOpen` without appending

#### Scenario: Other types and boards remain independent

- **WHEN** a source for `F` is registered on one board and a direct post targets a different exact type or a different board
- **THEN** that source does not cause the post to be rejected

### Requirement: Invalid source use fails synchronously

Operations on a zero-value `Source[F]` SHALL panic synchronously rather than initialize a source, append facts, record boundaries, or silently ignore termination.

#### Scenario: A source was not opened through a board

- **WHEN** `Post`, `Complete`, or `Cancel` is called on a zero-value `Source[F]`
- **THEN** the operation panics on the calling goroutine without changing board state
