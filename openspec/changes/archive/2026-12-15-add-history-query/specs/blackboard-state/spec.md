# Spec Delta

## MODIFIED Requirements

### Requirement: Invalid board use fails synchronously

Operations on a nil or zero-value board SHALL panic synchronously rather than silently initialize a board or ignore the operation.

#### Scenario: Constructor is bypassed

- **WHEN** an application posts, subscribes, queries, or completes a type using a nil or zero-value board
- **THEN** the operation panics on the calling goroutine before starting any subscription worker or invoking a query predicate

## ADDED Requirements

### Requirement: Synchronous exact-type history queries

The board SHALL expose `Query[T any](predicate func(T) bool) []T`. It SHALL synchronously return every candidate accepted by the predicate from the retained history of the exact type argument `T` on that board, in append order and preserving duplicate entries. Querying SHALL NOT resolve latest versions or deduplicate knowledge.

#### Scenario: Matching entries retain order and multiplicity

- **WHEN** the history for `int` contains `3, 2, 3, 4` and a query accepts odd values
- **THEN** the result is `3, 3`, in that order

#### Scenario: Exact types and board boundaries are respected

- **WHEN** boards contain entries posted under `string`, a defined string type, and `any`, and one board is queried for `string`
- **THEN** only entries posted under `string` on that board are candidates
- **AND** concrete string values posted under `any` are not included

#### Scenario: Nil values are valid query candidates

- **WHEN** a queried exact type's history includes a nil interface or typed nil pointer
- **THEN** the predicate receives that nil value as posted
- **AND** the result includes it if the predicate accepts it

#### Scenario: No entries match

- **WHEN** the requested type has no retained entries or its predicate rejects every candidate
- **THEN** the query returns a slice of length zero

### Requirement: Queries capture a fixed candidate snapshot

Each query SHALL capture one consistent snapshot of its exact type's retained entries during the call, before predicate evaluation. Querying SHALL be safe concurrently with posting, completion, other queries, and subscription operations. Posts accepted before the call begins SHALL be candidates; posts accepted after the snapshot SHALL NOT be candidates.

#### Scenario: Posting overlaps snapshot capture

- **WHEN** a post of the queried type overlaps snapshot capture
- **THEN** its entry is either included once in append order or excluded, consistently with the snapshot boundary

#### Scenario: Posting during filtering does not extend the query

- **WHEN** a query's first predicate invocation is blocked and another entry of the same type is posted
- **THEN** posting can finish before that predicate is released
- **AND** the query excludes the new entry when filtering resumes
- **AND** a later accepting query includes the entry

### Requirement: Query predicates run synchronously outside library locks

A query SHALL evaluate its predicate on the calling goroutine, once per candidate in append order, without holding library locks. Query SHALL NOT start a subscription worker or wait for subscription callbacks. Predicate calls within one query SHALL be serial. Panics from a predicate SHALL propagate normally without recovery or conversion to an error result.

#### Scenario: A predicate posts to its own type

- **WHEN** a predicate posts a new entry of the type being queried
- **THEN** the post can finish without a library-induced deadlock
- **AND** the new entry does not become a candidate in that query

#### Scenario: A predicate queries or completes its own type

- **WHEN** a predicate performs a nested query with a terminating predicate or completes the queried type
- **THEN** the operation can finish without a library-induced deadlock
- **AND** the outer query continues evaluating its original candidates

#### Scenario: A subscription queries the board

- **WHEN** a subscription callback queries its own message type
- **THEN** the query can finish without a library-induced deadlock
- **AND** its candidates include the entry whose callback is running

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

Querying SHALL NOT consume or remove retained entries, advance subscription cursors, or change completion state. Open and completed types SHALL both be queryable, independently of subscriber progress or errors. Querying an empty open type SHALL NOT prevent subsequent posts.

#### Scenario: A completed type is queried

- **WHEN** a type with retained entries is completed and then queried
- **THEN** matching retained entries are returned in append order
- **AND** the type remains sealed against posting

#### Scenario: Repeated queries do not consume knowledge

- **WHEN** an application queries a type repeatedly and later creates an unfiltered subscription
- **THEN** each query can search its complete snapshot
- **AND** the subscription can still process the complete retained history

#### Scenario: A participant is paused or blocked

- **WHEN** a subscription is blocked in its callback or paused by an error and another caller queries its type
- **THEN** the query can finish without waiting for that subscription
- **AND** the query does not clear its error or alter its progress

#### Scenario: Querying an empty open type does not seal it

- **WHEN** an application queries a type with no entries and then posts an entry of that type
- **THEN** the post succeeds and that entry is available to later queries
