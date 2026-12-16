// Package blackboard implements the Blackboard design pattern: an in-memory
// repository of typed application knowledge for one cause or unit of work.
//
// Create a new board for each cause, such as a single investigation. A board is
// not a reusable event bus: knowledge remains available to late participants.
// All history is retained in memory, so memory usage grows with contributions.
// There is no persistence, eviction, retention cap, or reset operation.
//
// Query synchronously filters a snapshot of all retained entries for its exact
// type across all source lifetimes, preserving append order and duplicates.
// Boundaries are neither returned nor passed to predicates.
// It copies candidates under the history lock, then evaluates its required
// predicate once per candidate on the calling goroutine, outside library locks.
// Later posts are excluded, including posts made by the predicate. Query does
// not consume history or change subscription progress. Its result has independent
// slice storage, but referenced data is shared: callers must synchronize mutation
// of that data and any predicate state shared between concurrent queries.
// A nil predicate or invalid board panics synchronously; predicate panics propagate.
//
// Open[T] registers an independently owned Source[T] for that exact type on the
// board. Source.Post returns nil when a fact is accepted. Source.Close closes
// that source idempotently, recording one ordered completion boundary only when
// the last source closes, even for an empty lifetime. Copies share one source
// lifetime. Owners must close sources, usually with defer source.Close().
// Register producers intended to share a boundary before starting their work so
// their lifetimes overlap: a gap between registrations records a boundary.
// Opening adds no history. Fresh sources can open after earlier ones close;
// retained history and closed handles remain unchanged.
//
// Direct board.Post returns ErrSourcesOpen while any source for its exact type
// is open. With no sources open it appends normally, before the first lifetime or
// after any boundary, without creating a boundary. Source.Post returns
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
// predicate and WhenComplete adds boundary notifications. Options are applied to a fresh
// configuration before initializing the subscription. The last option of each
// kind wins. Nil callbacks, filters, completion functions, or options panic
// synchronously. A filter for the wrong exact type also panics synchronously
// during registration, even when followed by a valid replacement.
//
// At each retained boundary, a subscription invokes its optional WhenComplete
// callback once and then continues processing. Late subscriptions replay every
// historical boundary in order, even after sources reopen. Filtering counts as
// consuming facts but never receives or suppresses boundaries. Consecutive empty
// source lifetimes each notify; an empty writable tail, catching up, and an
// initial absence of sources never imply completion.
// Completion callbacks run on their subscription's worker outside library locks
// and can query, post where allowed, subscribe, open or close sources, and use
// subscription controls. Later events wait for that callback to return, while
// independent subscriptions can progress.
//
// Historical processing and completion notification are asynchronous and can
// begin before Subscribe returns. If either callback uses its own subscription
// handle, publish that handle with a channel or other synchronization before
// letting the callback access it.
//
// Only Cancel terminates a subscription. Owners must cancel even after boundary
// notifications, then release board and handle references. WhenComplete does not
// establish a no-more-messages guarantee: do not permanently close a reused output
// channel from it. Use repeat-safe notifications instead.
// Cancellation creates no boundary and suppresses a completion callback
// that has not been admitted; the caller owns any alternative cleanup.
// Cancel does not wait for an active message or completion callback. Callback
// admission is synchronized with cancellation: an already admitted callback can
// finish, even if scheduling delays entry into user code. No later callback is
// admitted. User callbacks must return for their workers to exit.
// Subscription control methods are safe concurrently and from callbacks.
//
// A message callback error pauses only its subscription, including later
// predicates and completion notification. Inspect Error and call ClearError to
// resume after the failed entry; the failed entry is consumed and never retried
// automatically. An error on the final entry also delays completion until
// cleared. New facts and boundaries can accumulate while a participant is paused.
// ClearError resumes in order without replaying the failed fact or collapsing
// pending boundaries. Cancellation preserves callback errors, including errors
// returned by an already active callback, and makes ClearError a no-op.
// Completion callbacks have no error result. Panics from message callbacks,
// predicates, or completion callbacks are not recovered or converted into
// subscription errors; normal Go panic behavior applies.
package blackboard
