# Design

## Context

See `proposal.md` for motivation and the two capability specs for the behavioral contract. Inspection found no existing Go module, source, tests, or README to preserve. `braindump.md` is the starting API sketch.

The user confirmed that generic methods are intentional, histories are in-memory and cause-scoped, and cancellation is non-blocking. The installed toolchain is Go 1.27.3. [Go 1.27 release notes](https://go.dev/doc/go1.27) confirm method type parameters; generic methods cannot implement interface methods.

## Goals / Non-Goals

**Goals:**

- Make a board's retained knowledge the source of truth; delivery notifications are only wakeup hints.
- Keep user code outside internal locks, so callbacks can contribute knowledge and control subscriptions without deadlocking the board.
- Give append, registration, callback admission, failure, recovery, and cancellation explicit synchronization points.
- Keep the public API small and implementable with the standard library.

**Non-Goals:**

- Shared scheduling across boards, worker pools, durable logs, backpressure policies, or retry machinery.
- Enforcing the application's meaning of a cause or deciding when that cause is finished.
- Deep-copying arbitrary values, interrupting user code, or recovering user panics as callback errors.

## Decisions

### 1. Preserve the requested Go 1.27 API

Create module `github.com/theunrepentantgeek/blackboard`, package `blackboard`, with these public signatures:

```go
func NewBlackBoard() *Blackboard

func (b *Blackboard) Post[T any](message T)
func (b *Blackboard) Subscribe[T any](callback func(T) error) Subscription
func (b *Blackboard) SubscribeWithFilter[T any](callback func(T) error, filter func(T) bool) Subscription

func (s Subscription) Cancel()
func (s Subscription) Error() error
func (s Subscription) ClearError()
```

`Blackboard` is constructor-only and must not be copied after construction. `Subscription` is a small handle to shared private control state; copying the handle does not copy a mutex, cursor, or worker.

Reject nil callbacks, an explicitly nil filter passed to `SubscribeWithFilter`, and invalid zero-value receivers with clear synchronous panics before starting workers. These are programmer errors and the requested signatures have no error return. An internal unfiltered path need not construct a dummy predicate.

**Alternative:** Generic package functions or one board per type would work with earlier Go versions, but would discard the explicitly requested heterogeneous-board method API.

### 2. Store one append-only typed history per exact type

A board owns a mutex-protected registry keyed by `reflect.TypeFor[T]()`. Registry values hold private typed histories, such as `*history[T]`, rather than one dynamically typed message queue. Each history has its own mutex, retained `[]T`, and active subscription registry.

The exact type argument selects the history, not a value's dynamic type. A typed history preserves nil interfaces, typed nil pointers, defined types, and ordinary Go assignment semantics without per-message assertions. Type erasure is confined to the registry; the registry invariant ensures a key for `T` always contains `*history[T]`.

All subscriptions for a type share its append order. There is no global cross-type sequence. Repeated values are separate entries. Referenced objects are not cloned; applications must avoid unsynchronized mutation after posting.

Acquire the board registry lock only to obtain or create a history, then release it before locking that history. No operation acquires the board lock while holding a history lock.

**Alternative:** Per-subscription message queues duplicate knowledge and complicate historical replay; one board-wide lock unnecessarily couples unrelated types.

### 3. Register atomically with respect to appends and replay from cursor zero

Posting appends under the history mutex and signals registered subscriptions without waiting for user code. A subscription is registered under that same mutex with cursor zero, then its dedicated worker is started and initially signaled.

Every append is therefore either already visible in retained history when registration occurs or is followed by a notification to the registered subscriber. Historical and live entries use the same cursor path; there is no separate replay-to-live handoff where entries could be omitted or duplicated.

Use a private capacity-one wakeup channel per subscription. Signals are non-blocking and coalesced; never close a wakeup channel while posters can signal it. A worker drains available history, then waits for a signal. It always checks history and control state under the mutex before waiting or processing; a signal arriving between that check and the wait stays buffered.

**Alternative:** Polling wastes resources and introduces latency; treating notification counts as message counts risks loss when signals coalesce.

### 4. Serialize user code within one worker and synchronize callback admission

Each private typed subscription state contains its cursor, optional predicate, callback, stored error, terminal cancellation flag, and wakeup channel. Its owning history mutex protects cursor and control transitions. Only its worker invokes its predicate and callback.

The worker claims the next entry and advances its cursor under the history lock. Predicate and callback execution occurs outside the lock. A rejected entry needs no callback and stays consumed for this subscription. After a predicate accepts an entry, the worker reacquires the lock and checks cancellation before admitting the callback.

Callback admission and cancellation are serialized under the same mutex. Admission is the logical start of a callback: a callback admitted before cancellation is the one in-flight callback permitted to finish, even if the scheduler delays entry into user code. Cancellation prevents all later admissions. Document this concurrency boundary rather than promising to preempt execution at a wall-clock instant.

Callbacks and predicates can post, create subscriptions, and invoke subscription controls because user code holds no library lock. A callback that needs its returned subscription handle must wait for the caller to publish that handle safely: historical processing can begin before the subscribe call returns.

**Alternative:** Invoking user code while holding a lock would deadlock reentrant calls and make a slow participant block posting and other participants.

### 5. Treat errors as a pause, not a retry

After a callback returns, the worker stores a non-nil result under the history mutex and stops claiming entries while an error is present. The cursor already points beyond the failed entry, matching the explicit no-replay contract. Later posts remain in the history.

`Error()` reads the stored error under the same mutex. `ClearError()` clears a currently stored error on a live subscription and signals it. With no stored error it is a no-op, so clearing during a callback cannot acknowledge an error that has not happened yet.

Cancellation and error storage are separate state dimensions. Canceling does not fabricate or erase a callback error; an already admitted callback can still record its result. On a canceled subscription, `ClearError()` does nothing and cannot restart the worker.

**Alternative:** Automatic retries or replay on clearance could duplicate side effects and contradict `braindump.md`.

### 6. Make cancellation terminal and explicitly owned by the cause

`Cancel()` sets the terminal flag and removes the subscription from its history's active registry under the history mutex, then ensures a waiting worker is signaled. Repeat calls are no-ops. It never waits for a predicate or callback, so self-cancellation is safe.

An idle or errored worker exits when signaled. Active user code must return before its worker can exit; a filter finishing after cancellation must not admit a callback. Release worker-owned callback/filter references on exit where practical. Unregistering must not delete retained history or alter other subscriptions.

There is no board `Close` or `Reset` API in this version. Applications retain and cancel their subscription handles when the cause ends, then release board and handle references. A board becomes collectible once neither the application nor a worker retains it; cancellation alone does not force collection or erase knowledge.

**Alternative:** Waiting in `Cancel()` would allow a blocked callback to block the caller and would make callback self-cancellation deadlock.

### 7. Validate lifecycle races with explicit coordination

Use standard-library tests with channels and barriers to hold callbacks or predicates at known points. Use bounded timeouts only to fail stalled tests, not sleeps to establish ordering. Keep internal lifecycle synchronization testable so worker exit is observed directly rather than inferred from a process-wide goroutine count.

Cover retained replay, exact type identity and nil values, post/register overlap, common ordering under concurrent posts, filter skipping, independent workers, missed-wakeup boundaries, error recovery without replay, concurrent controls, cancellation during filters and callbacks, and callback reentrancy. Exercise concurrency tests with the race detector. Documentation examples demonstrate a single cause from creation through cancellation.

## Risks / Trade-offs

- [History grows without a bound] -> Document memory growth as intentional and scope each board to one cause; do not silently evict knowledge.
- [A callback or predicate never returns] -> Non-blocking cancellation protects callers but cannot stop that goroutine; document cooperative user-code lifetime.
- [Reference-valued messages can be mutated] -> Document assignment semantics and require application synchronization or immutable values.
- [Work can start before a subscription handle is returned] -> Examples use explicit coordination when a callback refers to its own handle.
- [One subscription goroutine and wakeup channel per participant] -> Favor simple, independent serial processing; do not add a pool without evidence.
- [A brief per-type mutex serializes appends and control operations] -> Keep critical sections free of user code and blocking notification sends.
- [Go 1.27 excludes older toolchains] -> Declare the minimum in `go.mod` and documentation rather than changing the API.

## Migration Plan

This is the initial library and has no existing consumers or stored data to migrate. Introduce module metadata, core state, subscription behavior, focused tests, and usage documentation in the task order. Rollback before adoption consists of removing the new implementation; no persistent state or external service needs migration.
