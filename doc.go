// Package blackboard implements the Blackboard design pattern: an in-memory
// repository of typed application knowledge for one cause or unit of work.
//
// Create a new board for each cause, such as a single investigation. A board is
// not a reusable event bus: knowledge remains available to late participants.
// All history is retained in memory, so memory usage grows with contributions.
// There is no persistence, eviction, retention cap, or reset operation.
//
// Query synchronously filters a snapshot of all retained entries for its exact
// type, including completed types, preserving append order and duplicates.
// It copies candidates under the history lock, then evaluates its required
// predicate once per candidate on the calling goroutine, outside library locks.
// Later posts are excluded, including posts made by the predicate. Query does
// not consume history or change subscription progress. Its result has independent
// slice storage, but referenced data is shared: callers must synchronize mutation
// of that data and any predicate state shared between concurrent queries.
// A nil predicate or invalid board panics synchronously; predicate panics propagate.
//
// Post returns nil when an entry is accepted. Complete[T] permanently seals only
// the exact type T on that board, even with no entries; later posts return an
// error matching ErrTypeComplete through errors.Is without appending.
// Completion is idempotent and preserves history for late replay. It does not
// wait for participants or automatically complete any other message type.
//
// A subscription processes the complete history for its exact type argument,
// then follows new contributions in that type's append order. Different types
// have no shared delivery order. Each subscription runs serially on its own
// goroutine; a slow participant does not block posting or other participants.
// Filtered subscriptions evaluate their predicate before the callback and skip
// rejected entries only for that participant; retained knowledge is unchanged.
//
// Subscribe accepts zero or more functional options: WithFilter adds a typed
// predicate and WhenComplete adds finalization. Options are applied to a fresh
// configuration before initializing the subscription. The last option of each
// kind wins. Nil callbacks, filters, completion functions, or options panic
// synchronously. A filter for the wrong exact type also panics synchronously
// during registration, even when followed by a valid replacement.
//
// After a type is completed, each subscription drains its history, invokes its
// optional WhenComplete callback once, then exits. Filtering counts as consuming
// entries. A late subscription still replays history and then completes, even
// when the history is empty. Catching up with an open type is not completion.
// Completion callbacks run on their subscription's worker outside library locks
// and can post, subscribe, complete types, and use subscription controls.
//
// Historical processing and completion notification are asynchronous and can
// begin before Subscribe returns. If either callback uses its own subscription
// handle, publish that handle with a channel or other synchronization before
// letting the callback access it.
//
// A subscriber can close its own output channels in WhenComplete: no message
// callback on that subscription will run afterward. Cancel a subscription if its
// participant stops before completion, then release board and handle references.
// Cancellation is not successful completion and suppresses a completion callback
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
// cleared. New knowledge can accumulate while a participant is paused if its type
// is still open. Cancellation preserves callback errors, including errors
// returned by an already active callback, and makes ClearError a no-op.
// Completion callbacks have no error result. Panics from message callbacks,
// predicates, or completion callbacks are not recovered or converted into
// subscription errors; normal Go panic behavior applies.
package blackboard
