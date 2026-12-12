package blackboard

import "reflect"

// SubscriptionOption configures a subscription before its worker starts.
// Options are applied in order; the last option of each kind wins.
// An option can be reused across subscriptions.
type SubscriptionOption func(*config)

type config struct {
	messageType  reflect.Type
	filter       any
	whenComplete func()
}

// WithFilter processes an entry only when predicate accepts it.
// The predicate runs once per entry, before its callback, on the same worker.
// Rejected entries advance only this subscription; retained history is unchanged.
// A nil predicate panics synchronously. A predicate for a different exact message
// type causes Subscribe to panic synchronously, even if a later option replaces it.
func WithFilter[T any](predicate func(T) bool) SubscriptionOption {
	if predicate == nil {
		panic("blackboard: nil subscription filter")
	}
	messageType := reflect.TypeFor[T]()
	return func(c *config) {
		if c.messageType != messageType {
			panic("blackboard: subscription filter type does not match message type")
		}
		c.filter = predicate
	}
}

// WhenComplete configures a callback for when a completed type's history is
// drained by this subscription, including late replay and filtered-out entries.
// It runs once on the subscription's worker, after message callbacks return and
// their errors are cleared. Cancellation suppresses it unless already admitted.
// A nil callback panics synchronously.
func WhenComplete(callback func()) SubscriptionOption {
	if callback == nil {
		panic("blackboard: nil subscription completion callback")
	}
	return func(c *config) {
		c.whenComplete = callback
	}
}
