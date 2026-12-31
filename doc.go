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
// completion boundaries. Neither consumes history nor changes subscription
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
// Indexes catch up on demand. Each lookup copies the unindexed suffix of history
// under the history lock, then runs the key function on the caller's goroutine
// outside library locks, once per newly indexed fact. Lookups through one index
// are serialized; the key function must not use the same index. A lookup sees
// every fact accepted before it began and excludes later posts, including posts
// made by the key function. An empty result only describes that snapshot: it is
// not producer completion, and a later lookup can find a newly posted fact.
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
// its lifetime; invalid or reused names return errors. Opening adds no history.
// Source.Post returns nil when a fact is accepted. Source.Close closes that
// source idempotently, recording its named completion boundary even for an empty
// lifetime or while other sources remain open. Copies share one source lifetime.
// Owners must close sources, usually with defer source.Close(). Fresh names can
// open after earlier sources close; retained history and closed handles remain.
//
// Direct board.Post returns ErrSourcesOpen once any source for its exact type
// has been registered, even after it closes. Before registration it appends
// normally without creating a boundary. Source.Post returns
// ErrSourceClosed after its source closes, even after another source opens.
// Both errors match through errors.Is, and rejected posts append nothing.
// Source registration, posting, and closure share one history synchronization
// order and do not execute or wait for participant work. Other exact types and
// boards remain independent. Operations on zero-value sources panic synchronously.
//
// A subscription processes the complete history for its exact type argument,
// then follows new contributions in that type's append order. Different types
// have no shared delivery order. Each subscription runs serially on its own
// goroutine; a slow participant does not block posting or other participants.
// Filtered subscriptions evaluate their predicate before the callback and skip
// rejected entries only for that participant; retained knowledge is unchanged.
//
// Subscribe accepts zero or more functional options: WithFilter adds a typed
// predicate, WhenComplete adds named boundary notifications,
// WhenAllSourcesComplete waits for a selected subset, OnError adds a fact callback
// error handler, and AfterCancelation adds a shutdown notification.
// Options are applied to a fresh configuration before initializing the
// subscription. The last option of each kind wins. Nil callbacks, predicates,
// handlers, and options panic synchronously. A filter for the wrong exact type
// also panics synchronously during registration, even when followed by a valid
// replacement. WhenComplete and WhenAllSourcesComplete are alternative completion
// options, so the last of either kind wins.
//
// At each retained boundary, a subscription invokes its optional WhenComplete
// callback once with that source's name and then continues processing.
// WhenAllSourcesComplete invokes its callback once when all selected names have
// completed, including during replay. It does not restrict delivered facts or
// prevent other sources from opening and posting. A misspelled name or one
// no source will ever use is a programming error that leaves it waiting;
// sources can be registered after subscribing. Late subscriptions replay every
// historical boundary in order.
// Before notification,
// the subscription processes all earlier facts, including those its filter rejects;
// filters never receive or suppress boundaries. Consecutive empty
// source lifetimes each notify; an empty writable tail, catching up, and an
// initial absence of sources never imply completion.
// Completion callbacks run on their subscription's worker outside library locks
// and can query, post where allowed, subscribe, open or close sources, and use
// subscription controls. Later events wait for that callback to return, while
// independent subscriptions can progress.
//
// Historical processing and completion notification are asynchronous and can
// begin before Subscribe returns. If user code on the worker uses its own
// subscription handle, publish that handle with a channel or other
// synchronization before letting it access the handle.
//
// Only Cancel terminates a subscription. Owners must cancel even after boundary
// notifications, then release board and handle references. WhenComplete does not
// establish a no-more-facts guarantee: do not permanently close a reused output
// channel from it. Use repeat-safe notifications instead.
// Cancellation creates no boundary and suppresses a completion callback
// that has not been admitted.
// Cancel does not wait for an active callback or error handler. Callback
// admission is synchronized with cancellation: an already admitted callback can
// finish, even if scheduling delays entry into user code. No later fact or
// completion callback is admitted. User code must return for its worker to exit.
// Subscription control methods are safe concurrently and from callbacks.
//
// AfterCancelation runs once on normal cancellation shutdown after any
// admitted filter, fact callback, completion callback, and resulting error
// handling have finished. It runs on the worker outside library locks and can
// safely release resources used only by that subscription. Cancel does not
// wait for the notification, which can run before an external Cancel returns.
// A subscription callback must return rather than wait for its own notification.
//
// A fact callback error pauses only its subscription by default. If configured,
// OnError runs once per failure, outside library locks, even if cancellation has
// already occurred. Later filters, facts, and completion notifications wait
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
// Completion callbacks have no error result. Invalid error handler results
// panic on the worker. Panics from fact callbacks, predicates, completion
// callbacks, or error handlers are not recovered or converted into subscription
// errors; normal Go panic behavior applies.
package blackboard
