# Design

## Context

Each exact fact type has its own `history[F]` guarded by its own mutex. `Open[F]` locks only that history and reserves the name in `history.sourceNames` for the board's lifetime. `Source[F]` ends with `Complete()` or `Cancel()`. The first call wins, and each records one named boundary. `Post` panics for programming errors (`ErrSourceClosed`, `ErrSourcesOpen`). `Open` returns errors (`ErrSourceNameEmpty`, `ErrSourceNameInUse`). The module targets Go 1.27, so methods can have type parameters.

See proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- One handle per participant, with one name across fact types, and a single `Complete`/`Cancel`.
- A connector's name cannot match any prior standalone source, so its milestones cannot be satisfied by another owner.
- Existing standalone-source behaviour is unchanged unless a connector claims the name.

**Non-Goals:**

- Atomic multi-type registration. Claims are made up front, but sources are created on demand.
- Ending an individual type's source early through the connector.
- Applying claims to other grouping designs (source groups, builders).
- An error-returning variant of `Connector.Post`.

## Decisions

### Name ownership and lifecycle

1. **One name for all of a connector's sources.** A connector's source for each type uses the connector's name. So `WhenAllSourcesComplete(cb, "scanner")` means the same on every type.
2. **Claims are board-wide and create nothing.** Opening a connector claims its name for every fact type in a new registry on the `Blackboard`. It registers no sources.
3. **Standalone sources can use any name not yet claimed.** The check is made when the source is created.
4. **Reject all clashes at connector creation.** A name previously used by any standalone source or connector on this board is unavailable. A historical standalone completion could otherwise satisfy a milestone expecting the connector, since completion matches by name.
5. **Dual entry points.** `OpenConnector` and `Connect[T]` return errors, and `MustOpenConnector` and `MustConnect[T]` panic with the same error.

6. **Reuse existing sentinel errors.** `ErrSourceNameEmpty` and `ErrSourceNameInUse` cover unavailable names. `ErrSourceClosed` covers use after the connector ends: `Connect[T]` returns it; `MustConnect[T]` and `Post[T]` panic. Wrapped errors include the name.
7. **`Connect[T]` on a type already connected is a silent success.** This makes `Connect` safe to call defensively.
8. **Claims and standalone names last for the board's lifetime.**

### Implementation approach

- **Registry:** `Blackboard` retains connector claims under `claimsMu` and indexes standalone names in a `sync.Map`. `OpenConnector` takes the write lock to check both registries and make a claim. `Open[F]` takes the read lock around the claim check, per-history registration, and recording the standalone name. Distinct types can still register the same standalone name.
- **Lock order:** `claimsMu` → `history.mu`, and `connector.mu` → `history.mu`. A connector's claim excludes all past and future standalone registrations for its name, so its private source creation does not need to check either registry.
- **Connector state:** a `sync.Mutex`, a `closed` flag, and the owned sources in creation order, each stored as a value keyed by `reflect.Type` that can be asserted back to `Source[T]` and that exposes `Complete`/`Cancel` through a small unexported interface.
- **Post path:** under `connector.mu`, look up or create the source (creation registers the name in `history.sourceNames` under `history.mu`). Then release `connector.mu` and call `Source[T].Post`. A `Complete` racing the post is therefore handled by the existing source semantics: the fact is accepted before the boundary, or `ErrSourceClosed` panics.
- **Terminal calls:** under `connector.mu`, set `closed` and end every owned source in creation order. No cross-type ordering is promised, because each boundary lives in its own history.

## Risks / Trade-offs

- [One retained index entry per distinct standalone name] → This avoids scanning typed histories on connector creation and keeps standalone names reusable across types.
- [Types never posted or connected get no boundary, so a subscriber waiting on `scanner` for such a type waits indefinitely] → Document this, and recommend `Connect` for every type a participant promises to produce.
- [Post loses the compile-time list of types a participant produces] → Accepted in exchange for less ceremony. Callers who want the list can `MustConnect` each type up front.
- [A new board-level lock on the `Open` path] → It's a read lock, so standalone opens don't serialize with each other.
