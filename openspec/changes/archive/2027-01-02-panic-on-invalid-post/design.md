# Design

## Context

`blackboard.go` checks source registrations and `source.go` checks the handle's closed state under the same per-type history mutex used for appends. Both rejection paths precede the append and already defer releasing the mutex. The [state delta](specs/blackboard-state/spec.md) changes how those paths report misuse, not what the history accepts.

The implemented `split-source-outcomes` change is not yet archived and also modifies `Concurrent append ordering`. This delta uses its `Complete`/`Cancel` model. When archiving, merge `split-source-outcomes` first so its older post-error wording does not overwrite this delta.

## Goals / Non-Goals

**Goals:** Keep valid posting to a single statement, fail synchronously on misuse, and preserve atomic admission and append order.

**Non-Goals:** No new posting modes, `TryPost` API, application-wide mode tracking, or changes to registration, terminal outcomes, or subscriber errors. `Open` remains legal after earlier direct posts; it still prevents later direct posts for that exact board and type.

## Decisions

1. **Panic at the existing guards with the existing sentinel values.** Remove both result types and success returns. Reuse the exported `ErrSourcesOpen` and `ErrSourceClosed` values as panic payloads to preserve the established diagnostics and make rejection tests unambiguous. Keeping an error or boolean result would retain per-call handling for misuse; silently ignoring the post would make a normal return misleading.
2. **Keep the guard and append under one lock.** Retain deferred unlock on the panic path, so other operations on that history can proceed even if the caller recovers. Checking first outside the lock would allow a post across a registration or terminal boundary. Do not recover in the library or change the existing invalid-receiver panics.
3. **Make lifecycle ordering the caller's responsibility.** Applications should choose direct posting or named sources. A source owner must finish any in-flight and future posting before recording completion or cancellation. Use cooperative cancellation to stop producers and wait until they are done posting before recording `source.Cancel()`. The library still serializes overlapping operations; a post ordered on the rejected side now panics instead of returning an error.

## Risks / Trade-offs

- **Previously handled races can now panic.** Document the ordering requirements and test both orderings. Capture expected panics in the posting goroutine in race tests, and assert that rejected facts are absent and later operations on the same history can proceed.
- **Mechanical migration can remove unrelated error checks.** Update only uses of `Post` results. Keep checks on `Open` and errors returned by subscription callbacks.

## Migration Plan

Replace `if err := ...Post(fact); err != nil { ... }` and other result-dependent uses with statement calls after ensuring the publisher is eligible to post. Adjust callers that pass a `Post` method value where an error-returning function was required. Fix invalid publishing sequences rather than adding routine panic recovery. Update package docs and examples with the signatures; there is no data migration.
