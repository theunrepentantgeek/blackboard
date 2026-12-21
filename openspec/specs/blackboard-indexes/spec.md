# blackboard-indexes Specification

## Purpose

Provide optional keyed views of retained facts for efficient repeated lookups without replacing the board as the source of truth.

## Requirements

### Requirement: Typed index creation

The board SHALL expose `CreateIndex[F any, K comparable](keyFn func(F) K) *Index[F, K]`. An index SHALL refer to the exact type `F` on that board. Creation SHALL NOT run the key function or start a subscription worker.

#### Scenario: An index is created after posts
- **WHEN** an index is created for a type with retained facts
- **THEN** it can look up those facts without requiring another post
- **AND** creating it does not invoke its key function

#### Scenario: Exact types and boards remain independent
- **WHEN** facts are posted under distinct exact types or to distinct boards
- **THEN** an index sees only facts posted under its type on its board

### Requirement: Invalid index use fails synchronously

A nil key function or invalid board SHALL cause index creation to panic synchronously. Operations on a nil or zero-value index SHALL panic synchronously.

#### Scenario: A nil key function is supplied
- **WHEN** a caller creates an index with a nil key function
- **THEN** creation panics before evaluating any key or starting a worker

#### Scenario: A zero-value index is queried
- **WHEN** a caller invokes either lookup method on a zero-value index
- **THEN** the call panics synchronously

#### Scenario: A nil index is queried
- **WHEN** a caller invokes either lookup method on a nil index pointer
- **THEN** the call panics synchronously

### Requirement: Keyed lookup preserves retained facts

`Lookup(key K) []F` SHALL return every retained fact whose extracted key equals the requested key, in append order and preserving duplicate posts across source lifetimes. Boundaries SHALL NOT be passed to the key function or returned. Keys use Go map equality.

#### Scenario: Multiple matching facts and lifetimes
- **WHEN** facts with keys `a`, `b`, and `a` are posted, a source lifetime ends, and another `a` fact is posted
- **THEN** lookup of `a` returns all three matching facts in append order

#### Scenario: No facts match
- **WHEN** no retained fact in the lookup snapshot has the requested key
- **THEN** lookup returns a slice of length zero

#### Scenario: Nil facts are indexed
- **WHEN** a retained fact is a nil interface or typed nil pointer and the key function accepts it
- **THEN** the function receives that value and lookup can return it

### Requirement: Single-result lookup requires exactly one match

`GetByKey(key K) (F, bool)` SHALL return the matching fact and true if and only if exactly one retained fact matches in its snapshot. For zero or multiple matches it SHALL return the zero value of `F` and false.

#### Scenario: One fact matches
- **WHEN** exactly one fact matches a key
- **THEN** `GetByKey` returns that fact and true

#### Scenario: No fact or multiple facts match
- **WHEN** zero facts or more than one fact match a key, including repeated identical posts
- **THEN** `GetByKey` returns the zero value of `F` and false
- **AND** `Lookup` remains available to distinguish the cases

### Requirement: Lookups capture a fixed history snapshot

Each index lookup SHALL include all matching facts accepted before the call begins and SHALL capture a fixed snapshot during the call. A concurrent post overlapping capture SHALL be included once or excluded; posts accepted after capture SHALL be excluded.

#### Scenario: A post occurs while keys are extracted
- **WHEN** a lookup blocks in its key function after capturing its snapshot and a new fact is posted
- **THEN** the post can finish before the key function resumes
- **AND** that lookup excludes the new fact
- **AND** a later lookup includes it if its key matches

### Requirement: Catch-up is incremental

An index SHALL catch up to its lookup snapshot on demand, reusing its previously indexed history and processing newly retained facts in append order. Successfully indexed facts SHALL NOT be re-extracted on subsequent lookups through the same index.

#### Scenario: A later lookup sees new history
- **WHEN** a lookup indexes existing facts, new facts are posted, and another lookup runs
- **THEN** the later lookup includes matching new facts
- **AND** the key function is invoked for new facts but not for previously indexed facts

### Requirement: Index pointers own independent derived views

Each `CreateIndex` call SHALL create an independent derived view. Copies of an index pointer SHALL share its view; the index value MUST NOT be copied. The board SHALL NOT retain index pointers or require cancellation; releasing all pointers SHALL permit the derived view to be reclaimed.

#### Scenario: Pointer copies share catch-up
- **WHEN** one index pointer is copied and a lookup through one pointer indexes facts
- **THEN** a lookup through the other pointer reuses that indexed history

#### Scenario: Two indexes use different keys
- **WHEN** two indexes are created for the same fact type with different key functions
- **THEN** each lookup uses its own key function and derived view

### Requirement: Concurrent use does not change board lifecycles

Index lookups SHALL be safe concurrently with other lookups, posts, source operations, queries, and subscriptions. Indexing SHALL NOT consume or modify history, change source or subscription state, or make posts wait for key function execution.

#### Scenario: A subscriber is blocked
- **WHEN** a subscription callback is blocked and an index is queried for the same type
- **THEN** lookup can complete without waiting for the callback

#### Scenario: Source lifetimes continue
- **WHEN** an index is queried before and after a source closes and another source opens
- **THEN** its lookups include matching retained facts from all captured lifetimes
- **AND** source and subscription behavior remains unchanged

### Requirement: Results and keys follow shallow value semantics

`Lookup` SHALL return slice storage independent of the index and other lookup results. Facts SHALL use ordinary Go assignment semantics. Callers MUST keep each fact's extracted key stable and synchronize mutation of shared referenced data.

#### Scenario: A result slice is modified
- **WHEN** a caller reorders, replaces, or appends to a lookup result
- **THEN** the board and later lookup results remain unchanged

#### Scenario: A fact contains a pointer
- **WHEN** lookup returns a fact containing a pointer
- **THEN** the pointer refers to the same data supplied by the poster
- **AND** the caller is responsible for synchronizing access and preserving its extracted key

### Requirement: Index lookup is not producer completion

A lookup SHALL report its captured snapshot, not establish that producers have finished or that no further matching facts can be posted.

#### Scenario: A key is absent before a later post
- **WHEN** a lookup finds no match while further posts remain possible
- **THEN** the empty result does not imply producer completion
- **AND** a subsequent lookup can return a newly posted matching fact

### Requirement: Key function panics propagate

Key functions SHALL run synchronously on the lookup caller's goroutine outside the history lock. Panics SHALL propagate normally without corrupting the index or leaving its locks held.

#### Scenario: Key extraction panics
- **WHEN** a key function panics during catch-up and a caller recovers
- **THEN** a later lookup can retry the unindexed fact without duplicating already indexed facts
- **AND** posting and querying the board remain usable
