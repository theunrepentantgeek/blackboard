// Package blackboard implements the Blackboard design pattern: an in-memory
// repository of typed application knowledge for one cause or unit of work.
//
// Create a new board for each cause, such as a single investigation. A board is
// not a reusable event bus: knowledge remains available to late participants.
// All history is retained in memory, so memory usage grows with contributions.
// There is no persistence, eviction, retention cap, or reset operation.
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
// Historical processing is asynchronous and can begin before Subscribe returns.
// If a callback uses its own subscription handle, publish that handle with a
// channel or other synchronization before letting the callback access it.
//
// Cancel every subscription when its participant or cause ends, then release the
// board and handle references. Cancel does not wait for an active callback.
// Callback admission is synchronized with cancellation: an already admitted
// callback can finish, even if scheduling delays entry into user code. No later
// callback is admitted. User callbacks must return for their workers to exit.
// Subscription control methods are safe concurrently and from callbacks.
//
// A callback error pauses only its subscription, including later predicates.
// Inspect Error and call ClearError to resume after the failed entry; the failed
// entry is consumed and never retried automatically. New knowledge continues to
// accumulate while a participant is paused. Cancellation preserves callback
// errors, including errors returned by an already active callback, and makes
// ClearError a no-op. Panics from callbacks or predicates are not recovered or
// converted into subscription errors; normal Go panic behavior applies.
package blackboard
