# Design

## Context

See `proposal.md` for motivation and scope and the two delta specs for the behavioral contract. `blackboard.go` already stores one mutex-protected typed history per exact `reflect.Type`; `subscription.go` gives each subscription a serial worker, cursor, capacity-one wake channel, cancellation state, and recoverable callback error.

The worker advances its cursor before invoking a message callback. Therefore cursor exhaustion alone cannot establish completion: the final callback must have returned and any failure must have been cleared. User code currently runs outside library locks, and this invariant must continue to hold.

The implemented baseline lives in the completed `add-blackboard-library` change rather than durable specs. Preserve its capability paths and archive it before this change; do not modify or archive it as part of this capture.

## Goals / Non-Goals

**Goals:**

- Add a terminal seal to the existing per-type append order without changing replay or introducing a second delivery queue.
- Serialize completion notification with message processing and cancellation admission, without waiting on user code from board or control operations.
- Preserve the requested option syntax, including non-generic `WhenComplete(func())`, while keeping filters typed at construction.
- Release completed subscription workers and their user-function references without discarding history.

**Non-Goals:**

- Board-wide shutdown, automatic propagation from completion of one type to another, reopening, or history cleanup.
- Cancellation notifications, retries, error-returning completion callbacks, or panic recovery.
- New runtime dependencies or a scheduler shared between subscriptions.

## Decisions

### 1. Public API and functional options

```go
var ErrTypeComplete error

type SubscriptionOption func(*config)

func (b *Blackboard) Post[T any](message T) error
func (b *Blackboard) Complete[T any]()
func (b *Blackboard) Subscribe[T any](
    callback func(T) error,
    options ...SubscriptionOption,
) Subscription

func WithFilter[T any](predicate func(T) bool) SubscriptionOption
func WhenComplete(callback func()) SubscriptionOption
```

`ErrTypeComplete` is a stable package sentinel created with `errors.New`, not a nil variable. Rejection must support `errors.Is`; returning the sentinel directly is sufficient. `Complete` has no error return. Subscription control signatures remain unchanged, and `SubscribeWithFilter` is removed.

Define `SubscriptionOption` in `options.go` as `func(*config)`, where `config` is an unexported, non-generic configuration struct. `WithFilter` and `WhenComplete` return functions that populate it, rather than interface implementations or option structs.

Each `Subscribe[T]` call creates a fresh config containing the exact subscription type, optional filter, and optional completion function. Store the typed predicate as `any` at this configuration boundary and the completion function as `func()`. Applying a filter option compares its captured `reflect.TypeFor[T]()` with the config's subscription type before assigning the predicate. After all options succeed, extract the predicate with a checked assertion to `func(T) bool` and initialize the typed subscription from the config. Do not construct or register subscription state until option application and validation finish.

Option constructors reject nil functions synchronously. Registration rejects nil option functions before calling them, and mismatched filters panic during option application. Apply options in argument order: the last filter replaces previous filters, and the last completion function replaces previous completion functions. Validate each filter before assignment so a later valid option cannot mask an invalid earlier one. Zero options leave the filter and completion function unset.

Options capture their supplied user functions, not a particular config or subscription. Reusing an option across subscriptions must not share mutable configuration or allow one subscription's overrides to affect another.

### 2. Approaches considered

**Chosen: seal the retained history, then let existing workers drain.** This uses the current history mutex, cursor, and wakeup mechanism. Each subscription can finish at its own pace, and late subscriptions still replay the same history.

**Rejected: close delivery channels or send a terminal value through history.** Channels are currently wake hints rather than delivery queues; closing a wake channel would complicate concurrent signaling. A terminal value is not a value of arbitrary `T`, and would mix lifecycle state with retained application knowledge.

**Chosen: shared, non-generic option functions applied to an internal config.** The user selected `type SubscriptionOption func(*config)` to collect configuration before initializing the subscription, while retaining `WithFilter(predicate)` and `WhenComplete(done)` without an explicit type on the completion option. Filter compatibility is validated during registration.

**Rejected: a sealed option interface with private option implementations.** It preserves the same call-site syntax but adds option representations and dispatch that config-mutating functions do not need.

**Rejected: generic `SubscriptionOption[T]`.** It would statically tie filters to a subscription but require completion options to carry `T`, generally making callers write `WhenComplete[Record](done)`.

### 3. Seal under the existing per-type mutex

Add a permanent completion flag to `history[T]`, protected by its mutex. `Complete[T]()` obtains or creates that history, sets its flag, and signals registered subscriptions. Repeated calls are no-ops. Completing an absent type creates a sealed empty history, preventing later posts from accidentally creating a new open history.

`Post[T]` checks the flag and appends under the same mutex. A rejected post returns an error without appending; an accepted post preserves existing wakeup and append-order behavior and returns nil. This gives posts and completion one synchronization boundary: overlapping posts either append before the seal or fail.

Retain the current lock order: release the board registry mutex before acquiring a history mutex. Neither operation runs user code, waits for a worker, nor closes wake channels.

### 4. Extend the worker with terminal completion admission

Add an optional completion function and a completed flag to the private subscription state. The history mutex protects terminal state and registry membership. Keep cancellation and callback error storage separate so cancellation still preserves errors from an already-admitted message callback.

At each worker iteration, while holding the history mutex:

1. Exit if canceled.
2. If a callback error is present, wait for a wakeup, even when the history is sealed and the cursor is exhausted.
3. If an entry remains, claim it and use the existing filter/message-callback path outside locks.
4. If caught up but the history is open, wait using the existing coalesced wakeup mechanism.
5. If caught up and sealed, mark the subscription completed and remove it from the active registry. This transition admits its optional completion callback.

After step 5, unlock, invoke the completion function if configured, and return. The same worker performed the last filter/message callback, so neither the cursor increment nor an in-flight callback can cause premature notification. Clear callback, filter, and completion-function references on worker exit.

```text
history:       open --Complete[T]()--> sealed

subscription:  processing <--> waiting for more entries
                    |
                    +--> paused by error --ClearError()--> processing
                    |
                    +--> sealed + drained + no error --> completed --> exit
                    |
                    +--> Cancel() --------------------> canceled --> exit
```

Completion notification is asynchronous, including for sealed empty histories, and can begin before `Subscribe` returns. Subscriptions with no completion option still unregister and exit. Different subscriptions never wait for one another.

### 5. Preserve cancellation and recovery semantics

Completion admission and cancellation use the same history mutex. If cancellation wins, there is no completion notification. If admission wins, that completion callback can finish even if cancellation returns before scheduling enters user code. `Cancel()` never waits for it.

`ClearError()` resumes an errored live subscription after its failed entry; a final-entry error therefore delays completion until cleared. It cannot restart a canceled or completed subscription. `Error()` remains safe and returns nil after successful completion. Calling controls on completed handles does not generate another notification.

An admitted message callback can still record its error after cancellation, as today. A completion callback has no error result; panics retain normal Go behavior. All user functions execute outside locks, so a completion callback can post another type, create subscriptions, complete types, or inspect/cancel a safely published handle. Work on other types does not happen automatically.

### 6. Keep replay and ownership intact

Completion does not delete history. A late subscription uses cursor zero and the same worker loop, including filtering and error recovery. An empty sealed history follows the same finalization path without a synthetic message.

Only the subscriber owns its output channels. The board does not close user channels; the subscriber can do so from `WhenComplete` because no later message callback can run on that subscription. If the subscriber is canceled, the caller remains responsible for any alternative cleanup.

## Risks / Trade-offs

- [Shared options permit a mismatched filter to compile] -> Validate exact filter type synchronously before worker registration; document the panic.
- [A blocked user function prevents that worker from exiting] -> Preserve cooperative user-code lifetime; board operations, cancellation, and peer subscribers remain non-blocking with respect to that function.
- [The final cursor is advanced before callback return] -> Admit completion only from the serial worker after callback return and error recording, never from `Complete`.
- [A completed type can still be paused forever by an uncleared error] -> Document explicit recovery as necessary for completion; do not silently discard the error.
- [Late replay retains completed histories in memory] -> Keep cause-lifetime retention intentional; this change adds no eviction.
- [No durable baseline specs exist yet] -> Record archive ordering and preserve original requirement names and scenarios in modified deltas.

## Migration Plan

1. Add exact-type sealing and post rejection while preserving existing successful-post behavior.
2. Introduce and validate functional options, migrating all `SubscribeWithFilter` uses and removing that method.
3. Add worker-side completion admission, drain/error/cancellation tests, and channel-closing examples.
4. Update `doc.go` to distinguish successful completion from cancellation, describe late replay, and document post errors.
5. Run focused tests during each step, then the package suite, race detector, formatting check, and `go vet`.

There is no persisted state to migrate. Rollback restores the prior API and worker behavior together; consumers using the new signatures or completion options must migrate back with it. Archive the original capability baseline before archiving this change. This capture itself changes no library code.
