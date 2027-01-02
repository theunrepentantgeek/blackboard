# Spec Delta

## ADDED Requirements

### Requirement: Key extraction permits concurrent lookups

Key functions SHALL run without library locks held and SHALL NOT be made to wait for another lookup's in-flight key extraction. Concurrent lookups through one index MAY invoke its key function concurrently and MAY invoke it more than once for the same uncommitted fact. Callers MUST synchronize shared callback state and tolerate repeated invocation.

#### Scenario: Concurrent indexes consult one another
- **WHEN** two indexes are catching up concurrently and each key function looks up the other index, with nested calls that terminate
- **THEN** neither lookup deadlocks on a library lock or a wait for the other lookup's key extraction
- **AND** both lookups return their correct snapshot results

#### Scenario: Concurrent extraction of one fact
- **WHEN** multiple lookups extract the same not-yet-indexed fact concurrently
- **THEN** the key function can run more than once for that fact
- **AND** the index retains exactly one entry for that post

#### Scenario: A key function invokes a nested lookup
- **WHEN** a key function makes a nested lookup whose key-extraction dependencies terminate
- **THEN** the nested lookup does not wait for an outer lookup's in-flight extraction

### Requirement: Key-function dependency limits are documented

Index documentation SHALL explain that key-function lookup dependencies MUST terminate and that non-terminating recursive dependencies are not detected by the library.

#### Scenario: Key functions depend recursively on unresolved keys
- **WHEN** key functions form a recursive dependency without a terminating path
- **THEN** callers cannot rely on the library to detect or resolve that dependency

## MODIFIED Requirements

### Requirement: Lookups capture a fixed history snapshot

Each index lookup SHALL include all matching facts accepted before the call begins and SHALL capture a fixed snapshot during the call. A concurrent post overlapping capture SHALL be included once or excluded; posts accepted after capture SHALL be excluded.

#### Scenario: A post occurs while keys are extracted
- **WHEN** a lookup blocks in its key function after capturing its snapshot and a new fact is posted
- **THEN** the post can finish before the key function resumes
- **AND** that lookup excludes the new fact
- **AND** a later lookup includes it if its key matches

#### Scenario: A later snapshot finishes catch-up first
- **WHEN** an earlier lookup has captured its snapshot and another lookup indexes a matching fact posted after that snapshot
- **THEN** the earlier lookup excludes that fact even if it completes after the later lookup
- **AND** the later lookup includes the fact in its own snapshot

#### Scenario: A later snapshot changes the number of matches
- **WHEN** a `GetByKey` lookup captures a snapshot containing exactly one match and another lookup indexes a later matching post
- **THEN** the earlier `GetByKey` returns the one match and true
- **AND** a lookup whose snapshot includes both posts observes both matches

### Requirement: Catch-up is incremental

An index SHALL catch up to its lookup snapshot on demand, reusing its previously indexed history and committing retained facts in append order. Each post SHALL be committed at most once to the index. A lookup SHALL NOT select a committed fact for extraction; work selected before commitment MAY invoke the key function or complete redundantly afterwards.

#### Scenario: A later lookup sees new history
- **WHEN** a lookup indexes existing facts, new facts are posted, and another lookup runs
- **THEN** the later lookup includes matching new facts
- **AND** the key function is invoked for new facts but not for previously indexed facts

#### Scenario: Overlapping lookups share committed progress
- **WHEN** concurrent lookups index overlapping history and a further lookup runs after both finish
- **THEN** each post appears once in append order in applicable results
- **AND** the further lookup does not re-extract previously committed facts

### Requirement: Key function panics propagate

Key functions SHALL run synchronously on the lookup caller's goroutine outside library locks. Panics SHALL propagate normally without corrupting the index or leaving its locks held.

#### Scenario: Key extraction panics
- **WHEN** a key function panics during catch-up and a caller recovers
- **THEN** a later lookup can retry the unindexed fact without duplicating already indexed facts
- **AND** posting and querying the board remain usable

#### Scenario: Another lookup commits a fact while extraction panics
- **WHEN** a key extraction panics while another lookup successfully commits that same fact
- **THEN** the panic propagates to the failing lookup's caller
- **AND** subsequent lookups reuse the committed fact without duplicating it
