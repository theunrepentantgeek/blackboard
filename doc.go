// Package blackboard implements the Blackboard design pattern: an in-memory
// repository of typed application knowledge for one cause or unit of work.
//
// Create a new board for each cause, such as a single investigation. A board is
// not a reusable event bus: knowledge remains available to late participants.
// All history is retained in memory, so memory usage grows with contributions.
// There is no persistence, eviction, retention cap, or reset operation.
//
// All[F]() returns a []F snapshot of all retained facts of exact type F. Query
// filters a snapshot of its predicate's exact fact type. Both read synchronously,
// preserving append order and duplicates across source lifetimes and omitting
// source boundaries. Neither consumes history nor changes subscription
// progress. Results have independent slice storage, but referenced data is
// shared: callers must synchronize mutation of that data.
//
// Both copy facts under the history lock. Query then evaluates its required
// predicate once per fact on the calling goroutine, outside library locks.
// Posts after the snapshot are excluded, including posts made by the predicate.
// Callers must synchronize any predicate state shared between concurrent queries.
// An invalid board or nil query predicate panics synchronously; predicate panics
// propagate.
//
// CreateIndex[F, K] returns an optional *Index[F, K]: a keyed view of the
// retained facts of exact type F, for repeated lookups by identity. Lookup
// returns every fact with a key, in append order with duplicates preserved;
// GetByKey returns a fact only when exactly one matches. Each CreateIndex call
// builds an independent view, so create an index once and share its pointer;
// pointer copies share catch-up, but the Index value must not be copied. Use
// Query for a one-off selection rather than a throwaway index. The board keeps
// no reference to indexes and nothing needs cancelling, but every index retains
// its own map of facts in addition to the board's history.
//
// Indexes catch up on demand. Each lookup captures a history snapshot, then runs
// the key function on the caller's goroutine outside library locks. Concurrent
// lookups can invoke the same key function concurrently and more than once for
// an in-flight fact; callers must synchronize callback state and tolerate
// repeated side effects. Nested lookup dependencies must terminate; the library
// does not detect recursive cycles. A lookup includes facts accepted before it
// began and excludes posts made after its snapshot, including posts made by the
// key function. An empty result only describes that snapshot: it is not producer
// completion, and a later lookup can find a newly posted fact.
// Key function panics propagate; facts indexed before the panic remain indexed
// and a later lookup retries the failed fact.
//
// Keys use Go map equality: interface keys need comparable dynamic values and
// non-reflexive keys such as NaN never match. Callers must keep each fact's key
// stable and synchronize mutation of referenced data. Lookup results have
// independent slice storage but share referenced data with posted values.
// A nil key function, invalid board, or nil or zero-value index panics synchronously.
//
// Open[F](name) registers an independently owned Source[F] for that exact type
// on the board. Names must be non-empty and unique for the type and board for
// its lifetime, and must not be claimed by a connector. Opening adds no history
// and returns an error for an empty or unavailable name.
// Source.Complete ends the source successfully; Source.Cancel ends it without
// declaring success.
// The first terminal call across all handle copies records its named boundary,
// even for an empty lifetime. It does not affect other sources or discard facts.
// Owners can defer source.Cancel() and call source.Complete() explicitly on
// success. Fresh names can open after earlier sources close.
//
// Board and source Post methods have no result. Choose direct posting or named
// sources for your application. Direct posting panics with ErrSourcesOpen once
// any source for that exact type and board has been registered, even after all
// sources close. Before registration it appends without creating a boundary.
// Source.Post panics with ErrSourceClosed after completion or cancellation,
// even after another source opens. Rejected posts append nothing. Stop and wait
// for all producers using a source to finish posting before calling Complete or
// Cancel.
// Source registration, posting, and termination share one history synchronization
// order and do not execute or wait for participant work. Other exact types and
// boards remain independent. Operations on zero-value sources panic synchronously.
//
// OpenConnector(name) claims a name across all types on the board for its
// lifetime, even after the Connector ends. Opening alone registers no sources.
// Connector.Post creates a named source on first use of its exact type.
// Connector.Connect[F] creates that source without appending a fact. Call
// Connector.MustConnect[F] up front for each type a participant promises to
// produce: types neither connected nor posted receive no boundary.
// The first Connector.Complete or Connector.Cancel closes all connected sources
// with that outcome, including connected types that have no facts.
//
// OpenConnector rejects any name previously used by a standalone source on the
// same board, even if that source ended. Further posts or connects to a closed
// connector report ErrSourceClosed. OpenConnector and Connect return errors;
// MustOpenConnector, MustConnect and Connector.Post panic instead. A nil or
// zero-value Connector panics synchronously.
//
// A subscription processes the complete history for its exact type argument,
// then follows new contributions in that type's append order. Different types
// have no shared delivery order. Each subscription runs serially on its own
// goroutine; a slow participant does not block posting or other participants.
// Filtered subscriptions evaluate their predicate before the callback and skip
// rejected entries only for that participant; retained knowledge is unchanged.
//
// Subscribe accepts zero or more functional options: WithFilter adds a typed
// predicate, WhenComplete and WhenCancelled add named source outcome
// notifications, WhenAllSourcesComplete waits for a selected subset to succeed,
// OnError adds a fact callback error handler, and AfterCancelation adds a
// subscription shutdown notification.
// Options are applied to a fresh configuration before initializing the
// subscription. The last option of each kind wins. Nil callbacks, predicates,
// handlers, and options panic synchronously. A filter for the wrong exact type
// also panics synchronously during registration, even when followed by a valid
// replacement. WhenComplete and WhenAllSourcesComplete are alternative completion
// options, so the last of either kind wins. WhenCancelled is independent.
//
// At each boundary for its exact type and board, a subscription invokes the
// matching optional WhenComplete or WhenCancelled callback with the source
// name, then continues processing. Late subscriptions replay every historical
// boundary in order. WhenAllSourcesComplete invokes its callback once when all
// selected sources complete successfully, including during replay. A watched
// cancellation makes that milestone unreachable; use WhenCancelled and check
// the source name to handle it. Sources can be registered after subscribing,
// but a name that never completes leaves the milestone waiting.
//
// Before notification, the subscription processes all earlier facts, including
// those its filter rejects; filters never receive or suppress boundaries. Empty
// source lifetimes each notify; an empty writable tail, catching up, and an
// initial absence of sources never imply an outcome.
// Source outcome callbacks run on their subscription's worker outside library
// locks and can query, post where allowed, subscribe, open or end sources, and
// use subscription controls. Later events wait for that callback to return,
// while independent subscriptions can progress.
//
// Historical processing and source outcome notification are asynchronous and can
// begin before Subscribe returns. If user code on the worker uses its own
// subscription handle, publish that handle with a channel or other
// synchronization before letting it access the handle.
//
// Only Cancel terminates a subscription. Owners must cancel even after boundary
// notifications, then release board and handle references. A source outcome
// does not guarantee no later facts: do not permanently close a reused output
// channel from its callback. Use repeat-safe notifications instead.
// Canceling a subscription creates no boundary and suppresses source outcome
// callbacks that have not been admitted.
// Cancel does not wait for an active callback or error handler. Callback
// admission is synchronized with cancellation: an already admitted callback can
// finish, even if scheduling delays entry into user code. No later fact or
// source outcome callback is admitted. User code must return for its worker to exit.
// Subscription control methods are safe concurrently and from callbacks.
//
// AfterCancelation runs once on normal subscription shutdown after any admitted
// filter, fact or source outcome callback, and resulting error handling have
// finished. It runs on the worker outside library locks and can
// safely release resources used only by that subscription. Cancel does not
// wait for the notification, which can run before an external Cancel returns.
// A subscription callback must return rather than wait for its own notification.
//
// A fact callback error pauses only its subscription by default. If configured,
// OnError runs once per failure, outside library locks, even if cancellation has
// already occurred. Later filters, facts, and source outcome notifications wait
// for the handler to return. PauseSubscription stores the error and pauses
// processing; ContinueSubscription handles it without storing it. Error cannot
// see a pending failure while the handler runs, and ClearError cannot clear it.
//
// In either case, the subscription moves past the failed fact without retrying it.
// For a stored error, call ClearError to resume in order without requiring another
// post or collapsing pending boundaries. Cancellation preserves unhandled errors,
// including errors stored after cancellation, and makes ClearError a no-op.
// Neither error result can restart a canceled subscription.
//
// Source outcome callbacks have no error result. Invalid error handler results
// panic on the worker. Panics from fact callbacks, predicates, source outcome
// callbacks, or error handlers are not recovered or converted into subscription
// errors; normal Go panic behavior applies.
package blackboard
