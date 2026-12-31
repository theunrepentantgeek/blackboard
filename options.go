package blackboard

import (
	"maps"
	"reflect"
)

// SubscriptionOption configures a subscription before its worker starts.
// Options are applied in order; the last option of each kind wins.
// An option can be reused across subscriptions.
type SubscriptionOption func(*config)

type config struct {
	factType         reflect.Type
	filter           any
	whenComplete     func(string)
	whenCancelled    func(string)
	onError          func(error) ErrorResult
	afterCancelation func()
}

// ErrorResult determines what a subscription does after a fact callback fails.
type ErrorResult string

const (
	// PauseSubscription stores the error and pauses processing until it is cleared
	// or the subscription is canceled. Cancellation preserves the stored error.
	PauseSubscription ErrorResult = "Pause"
	// ContinueSubscription handles the error without storing it. Processing
	// continues unless the subscription is canceled.
	ContinueSubscription ErrorResult = "Continue"
)

// WithFilter processes a fact only when predicate accepts it.
// The predicate runs once per fact, before its callback, on the same worker.
// Rejected facts advance only this subscription; retained history is unchanged.
// Source boundaries are never passed to or suppressed by the predicate.
// A nil predicate panics synchronously. A predicate for a different exact fact
// type causes Subscribe to panic synchronously, even if a later option replaces it.
func WithFilter[F any](predicate func(F) bool) SubscriptionOption {
	if predicate == nil {
		panic("blackboard: nil subscription filter")
	}

	factType := reflect.TypeFor[F]()

	return func(c *config) {
		if c.factType != factType {
			panic("blackboard: subscription filter type does not match fact type")
		}

		c.filter = predicate
	}
}

// WhenComplete configures a callback that receives the name of every
// successfully completed source of the subscribed type on the board,
// including historical replay and empty lifetimes.
// It runs serially on the subscription's worker outside library locks, after
// earlier fact callbacks return and their errors are handled or cleared.
// The subscription continues afterward until explicitly canceled: a boundary
// does not permit permanent output closure. Canceling the subscription suppresses
// notifications unless already admitted.
// A nil callback panics synchronously. WhenComplete and WhenAllSourcesComplete
// are alternatives; the last completion option wins.
func WhenComplete(callback func(string)) SubscriptionOption {
	if callback == nil {
		panic("blackboard: nil subscription completion callback")
	}

	return func(c *config) {
		c.whenComplete = callback
	}
}

// WhenCancelled configures a callback that receives the name of every canceled
// source of the subscribed type on the board, including historical replay and
// empty lifetimes. Like WhenComplete, it runs serially on the subscription's
// worker outside library locks after earlier facts and errors are processed.
// It does not notify of subscription shutdown or stop delivery.
// A nil callback panics synchronously. The last WhenCancelled option wins,
// independently of the completion option.
func WhenCancelled(callback func(string)) SubscriptionOption {
	if callback == nil {
		panic("blackboard: nil source cancellation callback")
	}

	return func(c *config) {
		c.whenCancelled = callback
	}
}

// WhenAllSourcesComplete invokes callback once after all named sources have
// completed successfully for this subscription. The names form a set and need
// not include every source of the subscribed type. Sources can be registered
// after subscribing, but if any named source is canceled or never completes,
// the callback will not run. Use WhenCancelled to observe source cancellations.
// The subscription remains active and all facts remain eligible for delivery.
// It panics synchronously for a nil callback, no names, or an empty name.
// This and WhenComplete are alternatives; the last completion option wins.
func WhenAllSourcesComplete(callback func(), names ...string) SubscriptionOption {
	if callback == nil {
		panic("blackboard: nil source completion callback")
	}

	if len(names) == 0 {
		panic("blackboard: no source names")
	}

	expected := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name == "" {
			panic("blackboard: empty source name")
		}

		expected[name] = struct{}{}
	}

	return func(c *config) {
		c.whenComplete = waitForSources(maps.Clone(expected), callback)
	}
}

func waitForSources(remaining map[string]struct{}, callback func()) func(string) {
	return func(name string) {
		if _, ok := remaining[name]; !ok {
			return
		}

		delete(remaining, name)

		if len(remaining) == 0 {
			callback()
		}
	}
}

// OnError configures a handler that runs once per non-nil fact callback error
// on the subscription's worker, outside library locks, even after cancellation.
// Later processing waits for the handler to return. Only PauseSubscription
// stores the error; ContinueSubscription handles it without storing it.
// Neither result retries the failed fact or restarts a canceled subscription.
// Without a handler, errors pause the subscription.
// A nil handler panics synchronously. An unrecognized result panics on the
// worker, and panics from the handler are not recovered.
func OnError(handler func(error) ErrorResult) SubscriptionOption {
	if handler == nil {
		panic("blackboard: nil subscription error handler")
	}

	return func(c *config) {
		c.onError = handler
	}
}

// AfterCancelation configures a callback that runs once when a canceled
// subscription finishes processing, including all admitted work and resulting
// error handling. It runs on the subscription's worker outside library locks
// and can begin before an external call to Cancel returns. It does not run at
// source completion or cancellation, or on abnormal worker exit.
// Callbacks must not wait for their own cancellation notification.
// A nil callback panics synchronously.
func AfterCancelation(callback func()) SubscriptionOption {
	if callback == nil {
		panic("blackboard: nil subscription cancellation callback")
	}

	return func(c *config) {
		c.afterCancelation = callback
	}
}
