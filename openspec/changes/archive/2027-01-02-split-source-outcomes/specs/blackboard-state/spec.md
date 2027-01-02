# Spec Delta

## MODIFIED Requirements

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

- **WHEN** `source.Post` overlaps `source.Complete` or `source.Cancel`
- **THEN** the post either succeeds before termination or returns an error matching `ErrSourceClosed` without appending
- **AND** an accepted fact precedes the terminal boundary

#### Scenario: Opening overlaps the final source closure

- **WHEN** a fresh named source opens concurrently with termination of another source
- **THEN** the terminating source records its own boundary regardless of which operation occurs first
- **AND** accepted posts and boundaries appear in their shared append order

#### Scenario: Direct posting overlaps source registration or closure

- **WHEN** a direct post overlaps opening or terminating a source of its exact type
- **THEN** it succeeds only if no source has been registered at its position in the shared operation order
- **AND** rejection returns an identifiable error without appending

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

### Requirement: Invalid source use fails synchronously

Operations on a zero-value `Source[F]` SHALL panic synchronously rather than initialize a source, append facts, record boundaries, or silently ignore termination.

#### Scenario: A source was not opened through a board

- **WHEN** `Post`, `Complete`, or `Cancel` is called on a zero-value `Source[F]`
- **THEN** the operation panics on the calling goroutine without changing board state
