# Design

## Context

See the proposal for motivation. `Index` currently protects its cursor and map with one mutex held across `catchUp`. The history mutex is released before `keyFn`, but the index mutex is not. The derived map contains facts without their history positions, so simply releasing the index mutex would also allow an earlier snapshot to observe entries added by a later lookup.

## Goals / Non-Goals

**Goals:**

- Keep a shared, incrementally committed index while allowing overlapping and nested extractions to make progress independently.
- Preserve each lookup's snapshot, ordered results, and per-fact panic recovery.

**Non-Goals:**

- Guarantee exactly-once callback invocation under concurrent or nested lookups.
- Detect dependency cycles or guarantee progress when user callbacks themselves do not terminate.
- Change public method signatures or board history and source lifecycles.

## Decisions

### Speculative extraction with ordered commit

Capture a history end position for each call. Under short index synchronization, select the next uncommitted history position within that snapshot; then extract its key on the calling goroutine with no library lock held. Reacquire the index mutex and commit the extracted fact only if the shared cursor still points to that position. If another lookup advanced the cursor, discard the redundant result and continue from the current cursor. Skip source boundaries in history order without invoking the key function.

Publish each successfully indexed fact and advance the cursor as one synchronized step. Release locks even if extraction or map access panics. A panic propagates to the caller, while committed prefix entries remain reusable; any uncommitted fact can be retried. A stale extraction may still invoke the key function after another caller has committed its selected fact.

Unlike a single catch-up owner or per-fact future, this approach does not make nested lookups wait for an in-flight extraction, which could recreate the original circular wait. It permits redundant work and concurrent calls to the same callback.

### Filter results by snapshot position

Retain a history position alongside each committed fact in the per-key view. At lookup time, copy only entries preceding the captured end position while holding the index mutex briefly. Count only those entries for `GetByKey`. This preserves a prior snapshot even if a concurrent or nested lookup commits newer history before the first call returns.

An unversioned per-key slice would expose later commits to earlier snapshots. Copying an entire private index per lookup would avoid that leak but would not provide the intended shared incremental view.

### Document callback compatibility and limits

Replace claims that same-index lookups are serialized or callbacks run once per new fact with the concurrent, possibly repeated extraction contract. Callers must synchronize callback state, tolerate repeated side effects, and keep keys stable. Nested lookups are supported when their dependency chains terminate; the library does not detect recursive cycles. Blocking created by application callbacks remains the application's responsibility.

## Risks / Trade-offs

- **Concurrent callback state or side effects**: Existing callbacks may rely on serialization or one invocation. Mark the change as breaking and document synchronization and retry requirements.
- **Repeated extraction under contention**: Independent callers can duplicate work. Reuse committed progress and document that speculative work is possible.
- **Snapshot and panic races**: Later commits or map-key panics could corrupt earlier results or leave locks held. Store positions, commit conditionally, and cover overlapping snapshots, panics, and concurrent retries with deterministic tests and the race detector.
- **Non-terminating dependencies**: Lock removal cannot resolve recursive callbacks with no terminating path. Document the limitation rather than introduce cycle detection.

## Migration Plan

Update the index implementation, tests, and public documentation together. Existing callers with mutable callback state must synchronize it and make repeated invocation safe before adopting the change. Rolling back restores the previous callback serialization and its deadlock risk; there is no persisted state migration.
