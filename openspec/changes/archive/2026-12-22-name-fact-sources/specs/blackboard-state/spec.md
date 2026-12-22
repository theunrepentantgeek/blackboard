# Spec Delta

## ADDED Requirements

### Requirement: Each named source closure records an ordered boundary

The first closure of each source SHALL append exactly one completion boundary carrying its name to its exact-type history, regardless of other open sources. The boundary SHALL follow all facts accepted before that closure and precede later facts and boundaries. No boundary SHALL be inferred merely from having zero open sources.

#### Scenario: One source closes while another remains open

- **WHEN** source `static` closes while source `dynamic` for the same type remains open
- **THEN** a boundary named `static` is retained
- **AND** `dynamic` remains able to post and eventually records its own boundary

#### Scenario: An empty source completes

- **WHEN** a source opens and closes without posting any facts
- **THEN** one boundary with its name is retained

#### Scenario: A new source opens before a subscriber catches up

- **WHEN** a source closes and a different named source opens and posts before a subscription reaches the recorded boundary
- **THEN** the subscription observes earlier facts, the named boundary, and the new fact in that order

#### Scenario: No source has ever opened

- **WHEN** no source has been registered for a type, including after direct posts only
- **THEN** that condition alone records no completion boundary

### Requirement: Direct posting rejects registered sources

Direct `board.Post[F]` SHALL fail without appending once any source for `F` has been successfully registered on that board, including after all sources close. Before the first registration, direct posting SHALL append normally and SHALL NOT record completion boundaries. Rejection SHALL return an error identifiable through `errors.Is`.

#### Scenario: A direct post conflicts with an open source

- **WHEN** an application calls `board.Post[F]` after a source for `F` has opened
- **THEN** the call returns the identifiable direct-post rejection error
- **AND** no rejected fact is retained

#### Scenario: Direct posting remains blocked after closure

- **WHEN** all registered sources for `F` have closed and an application directly posts `F`
- **THEN** the call returns the identifiable direct-post rejection error without appending

#### Scenario: Other types and boards remain independent

- **WHEN** a source for `F` is registered on one board and a direct post targets a different exact type or a different board
- **THEN** that source does not cause the post to be rejected

## MODIFIED Requirements

### Requirement: Concurrent append ordering

The board SHALL support concurrent direct and source posting, source opening and closure, and subscription creation without data races or lost accepted facts or boundaries. Each exact type SHALL have one append order shared by its subscriptions. Non-overlapping successful posts SHALL preserve call order; overlapping operations SHALL have one consistent order. No cross-type delivery order SHALL be guaranteed.

#### Scenario: Concurrent participants contribute knowledge

- **WHEN** multiple goroutines successfully post facts of the same type concurrently
- **THEN** every successful post contributes one retained fact
- **AND** all unfiltered, non-canceled subscriptions processing those facts successfully observe the same order

#### Scenario: Sequential contributions preserve order

- **WHEN** a successful post returns before a second successful post of the same type begins
- **THEN** every subscription processing both facts observes the first before the second

#### Scenario: A post races with completion

- **WHEN** `source.Post` and `source.Close` overlap
- **THEN** the post either succeeds before closure or returns an error matching `ErrSourceClosed` without appending
- **AND** an accepted fact precedes the boundary recorded by that closure

#### Scenario: Opening overlaps the final source closure

- **WHEN** a fresh named source opens concurrently with closure of another source
- **THEN** the closing source records its own boundary regardless of which operation occurs first
- **AND** accepted posts and boundaries appear in their shared append order

#### Scenario: Direct posting overlaps source registration or closure

- **WHEN** a direct post overlaps opening or closing a source of its exact type
- **THEN** it succeeds only if no source has been registered at its position in the shared operation order
- **AND** rejection returns an identifiable error without appending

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

### Requirement: Source closure is permanent and idempotent

`Source[F]` SHALL expose `Close()` with no return value. It SHALL close only that source and record its named boundary exactly once. Repeated sequential or concurrent closes, including through handle copies, SHALL have no additional effect. Closing SHALL NOT discard retained history, release the name for reuse, close other sources, cancel subscriptions, or prevent new differently named sources from opening.

#### Scenario: Copies close the same source

- **WHEN** copies of one source are closed concurrently
- **THEN** that source records exactly one named boundary
- **AND** other sources remain unchanged

#### Scenario: An old source is closed again during a later lifetime

- **WHEN** a source closes, a fresh differently named source opens, and the old handle is closed again
- **THEN** the fresh source remains registered and usable
- **AND** the repeated close records no additional boundary

## REMOVED Requirements

### Requirement: Last-source closure records an ordered boundary

**Reason**: Each source now records its own named completion, including while peers remain open.

**Migration**: Wait for the relevant source names instead of relying on the open-source count reaching zero.

### Requirement: Direct posting rejects active sources

**Reason**: Source registration permanently excludes subsequent direct posts for the exact type and board.

**Migration**: Post through a named source once any source has been registered for the type.
