# Design

## Context

`history[F]` serializes facts and completion boundaries under one mutex. `Source.Close` currently appends a boundary only when `openSources` reaches zero; `Post` permits direct posting again at that point. Each subscription replays that history on its own worker, and its options are reusable. See the proposal and delta specs for the changed contract.

## Goals / Non-Goals

**Goals:**

- Preserve one ordered, replayable stream per exact type and independent subscription workers.
- Make completion milestones reusable without sharing progress between subscriptions.
- Provide clear migration for callers of the existing source and completion APIs.

**Non-Goals:**

- Attribute individual facts to sources or filter facts by source.
- Declare a complete producer roster, freeze a fact type, or guarantee no later facts.
- Change Gocus or manage its provider, job, or cross-type lifecycle.

## Decisions

### Reserve names in per-type board state

Change source registration to `Open[F](name string) (Source[F], error)` and retain a set of all names ever registered for that history. Reject an empty or duplicate name with an identifiable error before changing state. Registration and direct-post admission use the same history lock, so concurrent registrations of one name have one winner and a direct post racing the first registration is ordered consistently. Once the set is nonempty, direct posting fails; an existing closed handle remains closed.

Returning an error makes duplicate dynamic registrations explicit. Panicking would preserve the old single-result shape but treats a runtime collision as a programming-only error. Keeping names only while sources are open would permit ambiguous replay and is excluded.

### Store a boundary for each source

Store the source name on its source state and on every completion history item. Under the existing history lock, the first `Close` appends that item's name after all earlier accepted posts, even if other sources remain open. Subsequent closes do nothing. Query continues to skip completion items; facts remain ordinary shared entries without source metadata.

Waiting for the last open source would lose intermediate names and reinstate the lifetime-overlap constraint. A separate completion stream would need additional ordering machinery to preserve fact-before-completion semantics.

### Track requested names per subscription

Change `WhenComplete` to accept `func(string)` and dispatch the name of each retained boundary. Add `WhenAllSourcesComplete(callback func(), names ...string)` as another completion option: it deduplicates the names, rejects an empty set or empty name, and tracks outstanding names separately for each subscription. Snapshot the option's inputs and allocate tracking state when it is applied to a subscription, not when it is constructed. The last completion option wins, consistent with existing option replacement; raw and aggregate completion callbacks are alternatives on one subscription.

The worker processes historical and live completion items identically and invokes the milestone at most once after processing the last required name. Existing serial dispatch, cancellation, error handling, and filtering rules apply. This set is deliberately a subset: later sources and facts remain possible. A misspelled name or one no source will ever use is a programming error that leaves the subscription waiting. A source may be registered after subscription, so names cannot be checked for existence at registration.

An application could count raw callbacks itself, but a reusable helper avoids repeated bookkeeping. A board-wide expected roster would conflate subscriber milestones with global admission and freezing.

## Risks / Trade-offs

- [API break for source opening and completion callbacks] -> Update package docs, examples, and tests together; communicate changed signatures and error handling.
- [A subset milestone can be mistaken for global completion] -> Document that other sources can still post, including before or after the milestone, and that subscribers receive all facts of the type.
- [Source names accumulate for the board lifetime] -> Retain only the names needed for uniqueness, matching the existing lifetime retention of fact history.
- [A shared helper option could accidentally share progress] -> Verify reused options across independent subscriptions, including historical replay and overrides.

## Migration Plan

Migrate source registrations to supply distinct names and handle registration errors. Change completion callbacks to accept names or replace manual counting with the subset helper. Route direct posts through named sources after the first registration. Update tests and examples alongside the implementation; rollback requires reverting callers and the library together because the public API changes.
