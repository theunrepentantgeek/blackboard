# Design

## Context

See [proposal.md](proposal.md) for motivation. Each exact-type history already serializes posts and source closure under one lock. Subscription workers observe the same ordered history independently. Fact snapshots and index catch-up read that history but do not expose its boundaries.

## Goals / Non-Goals

**Goals:** Reuse existing ordering and callback admission for both terminal outcomes. Keep the successful completion path and milestone behavior intact when no source is canceled.

**Non-goals:** Do not add cancellation reasons, fact rollback, producer attribution on facts, or a separate milestone failure API. Do not change existing post errors or subscription shutdown controls.

## Decisions

1. **Store the outcome in the existing history.** Keep a single closed flag shared by source handle copies, and have both terminal methods use a private helper to check and set it and append the corresponding boundary under the exact-type history lock. Add a distinct cancellation item kind alongside completion. This keeps one ordering point for accepted posts and terminal operations; a separate notification channel would require coordinating it with replay and could reorder callbacks. The handle need not store the outcome again because only subscribers consume it, from history.
2. **Route by boundary kind on the existing worker.** Dispatch the new kind through a separate `whenCancelled` configuration slot, including normal worker cleanup. The worker's existing cursor, admission checks, and error pause apply to either kind, so no new goroutine or callback lock is needed. Keep `WhenAllSourcesComplete` on the successful completion path: canceled names can never be reused on that board and type, so they can never become successes. An aggregate failure callback would duplicate information already available via the independent source cancellation callback.
3. **Keep fact readers explicit about known boundary kinds.** Have `snapshotFacts` (used by `All` and `Query`) and index catch-up skip either boundary kind while retaining rejection of unknown kinds. Treating every non-fact item as a boundary would mask invalid history. Index catch-up still advances its cursor past each boundary.
4. **Remove the ambiguous operation instead of aliasing it.** `Close()` as an alias for `Complete()` would preserve accidental success; aliasing it to `Cancel()` would silently change successful consumers. A compile-time break makes producers choose explicitly.

## Risks / Trade-offs

- **Deferred success can misclassify an early exit.** Document the safe default as `defer source.Cancel()` plus an explicit `source.Complete()` after the work succeeds.
- **The success milestone can remain pending indefinitely.** Document that a watched cancellation makes success impossible, and show how to pair the milestone with `WhenCancelled` and check the source name. A cancellation is not a signal to stop the subscription automatically.
- **New history cases can be missed by fact readers.** Exercise a mixed history in `All`, `Query`, and index tests, including the fact after cancellation.

## Migration Plan

Replace `Close()` on successful producer paths with `Complete()` and on abandon or cleanup paths with `Cancel()`. Keep consumers' `WhenComplete` and `WhenAllSourcesComplete` callbacks for success; add `WhenCancelled` where they need to observe cancellation. No stored-data migration is needed because history is in-memory only.
