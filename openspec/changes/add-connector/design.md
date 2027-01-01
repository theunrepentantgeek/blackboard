# Design

## Context

Each exact fact type has its own `history[F]` guarded by its own mutex. `Open[F]` locks only that history and reserves the name in `history.sourceNames` for the board's lifetime. `Source[F]` ends with `Complete()` or `Cancel()`. The first call wins, and each records one named boundary. `Post` panics for programming errors (`ErrSourceClosed`, `ErrSourcesOpen`). `Open` returns errors (`ErrSourceNameEmpty`, `ErrSourceNameInUse`). The module targets Go 1.27, so methods can have type parameters.

See proposal.md for motivation.

## Goals / Non-Goals

**Goals:**

- One handle per participant, with one name across fact types, and a single `Complete`/`Cancel`.
- A failure to create a source cancels what the connector already owns.
- Existing standalone-source behaviour is unchanged unless a connector claims the name.

**Non-Goals:**

- Atomic multi-type registration. Sources are created on demand, and a clash is found when a type is first used.
- Ending an individual type's source early through the connector.
- Applying claims to other grouping designs (source groups, builders).
- An error-returning variant of `Connector.Post`.

## Decisions

### Confirmed during exploration of #34

1. **One name for all of a connector's sources.** A connector's source for each type uses the connector's name. So `WhenAllSourcesComplete(cb, "scanner")` means the same on every type.
2. **Claims are board-wide and create nothing.** Opening a connector claims its name for every fact type in a new registry on the `Blackboard`. It registers no sources.
3. **Standalone sources can use any name not yet claimed.** The check is made when the source is created.
4. **A late clash is a programming error.** A connector opened after standalone sources used its name may clash when it creates a source for one of those types. `Post` panics in that case.
5. **A failure to create a source cancels the connector's existing sources** before the failure is reported.
6. **A second claim of the same name fails.** Without that, the registry would mean nothing.
7. **Dual entry points.** `OpenConnector` and `Connect[T]` return errors, and `MustOpenConnector` and `MustConnect[T]` panic with the same error. `MustConnect` behaves like `Post` on a clash, so deleting an early `MustConnect` call changes only *when* a clash surfaces, not *how*.

### Made while drafting (please review)

8. **Reuse existing sentinel errors.** `ErrSourceNameEmpty` and `ErrSourceNameInUse` cover connector names and clashes, and `ErrSourceClosed` covers use after the connector ends. Errors are wrapped with `eris.Wrap(err, ...)` to include the name and, for clashes, the fact type. *Alternative:* a new `ErrNameClaimed`. I rejected it because callers already test `ErrSourceNameInUse` for "this name isn't available".
9. **After a failure, the connector is cancelled and stays closed.** This follows from decision 5: once every owned source is cancelled, the connector cannot sensibly go on posting. Later `Post` panics with `ErrSourceClosed`.
10. **`Connect[T]` on a closed connector returns `ErrSourceClosed`** rather than panicking, which is consistent with the error variant of the pair. `MustConnect` panics with it.
11. **`Connect[T]` on a type already connected is a silent success.** This makes `Connect` safe to call defensively.
12. **Claims last for the board's lifetime**, as source names already do.

### Implementation approach

- **Registry:** a `claims map[string]struct{}` on `Blackboard` guarded by a new `sync.RWMutex` (`claimsMu`). `OpenConnector` takes the write lock. `Open[F]` takes the read lock around its existing per-history check and registration, so a claim and a standalone registration of the same name are ordered consistently.
- **Lock order:** `claimsMu` → `history.mu`, and `connector.mu` → `history.mu`. A connector creating its own source does not consult `claimsMu`: it owns the claim, and only `history.sourceNames` can clash. There is no cycle.
- **Connector state:** a `sync.Mutex`, a `closed` flag, and the owned sources in creation order, each stored as a value keyed by `reflect.Type` that can be asserted back to `Source[T]` and that exposes `Complete`/`Cancel` through a small unexported interface.
- **Post path:** under `connector.mu`, look up or create the source (creation registers the name in `history.sourceNames` under `history.mu`). Then release `connector.mu` and call `Source[T].Post`. A `Complete` racing the post is therefore handled by the existing source semantics: the fact is accepted before the boundary, or `ErrSourceClosed` panics.
- **Terminal calls:** under `connector.mu`, set `closed` and end every owned source in creation order. No cross-type ordering is promised, because each boundary lives in its own history.

## Risks / Trade-offs

- [A clash is found only on first use of a type, possibly mid-run] → This is intended (decision 4). `Connect`/`MustConnect` at startup moves the failure to setup for callers who want that.
- [Types never posted or connected get no boundary, so a subscriber waiting on `scanner` for such a type waits indefinitely] → Document this, and recommend `Connect` for every type a participant promises to produce.
- [Post loses the compile-time list of types a participant produces] → Accepted in exchange for less ceremony. Callers who want the list can `MustConnect` each type up front.
- [A new board-level lock on the `Open` path] → It's a read lock, so standalone opens don't serialize with each other.
