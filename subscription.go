package blackboard

import (
	"fmt"
	"reflect"
)

// Subscription is a handle to an independently progressing participant.
// Copies share the same cursor and control state. Its zero value is invalid.
type Subscription struct {
	control subscriptionControl
}

type subscriptionControl interface {
	cancel()
	err() error
	clearError()
}

type subscriptionState[F any] struct {
	history          *history[F]
	callback         func(F) error
	filter           func(F) bool
	whenComplete     func(string)
	whenCancelled    func(string)
	onError          func(error) ErrorResult
	afterCancelation func()
	wake             chan struct{}
	itemIndex        int
	canceled         bool
	failure          error
}

// Subscribe starts asynchronous, serial processing of all retained and future
// facts posted under the exact type argument F. Historical processing does
// not require another post, and can begin before Subscribe returns.
// Each retained source boundary passes its name to the matching optional
// WhenComplete or WhenCancelled callback after earlier facts and errors are
// processed. WhenAllSourcesComplete is an alternative to WhenComplete that
// waits for successful completion of the requested subset. Boundaries do not
// terminate the subscription; its owner must call Cancel.
// Options also configure filtering, error handling, and shutdown notification.
// By default all facts are eligible for delivery and fact callback errors pause
// processing.
// A nil callback, nil option, mismatched filter type, or invalid board panics
// synchronously without starting a worker.
func (b *Blackboard) Subscribe[F any](callback func(F) error, options ...SubscriptionOption) Subscription {
	if callback == nil {
		panic("blackboard: nil subscription callback")
	}

	cfg := config{
		factType: reflect.TypeFor[F](),
	}

	for _, option := range options {
		if option == nil {
			// A nil option is a development error, not a runtime failure.
			panic("blackboard: nil subscription option")
		}

		option(&cfg)
	}

	var filter func(F) bool
	if cfg.filter != nil {
		var ok bool

		filter, ok = cfg.filter.(func(F) bool)
		if !ok {
			panic("blackboard: subscription filter type does not match fact type")
		}
	}

	h := b.history[F]()
	state := &subscriptionState[F]{
		history:          h,
		callback:         callback,
		filter:           filter,
		whenComplete:     cfg.whenComplete,
		whenCancelled:    cfg.whenCancelled,
		onError:          cfg.onError,
		afterCancelation: cfg.afterCancelation,
		wake:             make(chan struct{}, 1),
	}
	h.mu.Lock()
	h.subscriptions[state] = struct{}{}
	h.mu.Unlock()

	go state.run()

	return Subscription{
		control: state,
	}
}

// Cancel permanently stops the subscription without waiting for user code.
// A fact or source outcome callback admitted before cancellation can finish.
// Admission is its logical start, even if scheduling delays entry into user code.
// An admitted fact callback still invokes its error handler if it fails.
// No later fact or source outcome callback is admitted. Cancel is idempotent
// and safe to call from a callback or error handler. It does not wait for an
// AfterCancelation callback.
func (s Subscription) Cancel() {
	s.validControl().cancel()
}

// Error returns the stored, uncleared fact callback error, or nil.
// A failure is not stored while its error handler is running or after the
// handler returns ContinueSubscription. Without a handler or with a
// PauseSubscription result, the stored error pauses further processing.
// Cancellation preserves stored errors, including errors stored after cancellation.
func (s Subscription) Error() error {
	return s.validControl().err()
}

// ClearError clears a stored error and resumes after the failed entry.
// The failed entry is not replayed, and no new post is needed to resume.
// It has no effect when no error is stored or the subscription is canceled.
// It cannot clear a failure whose error handler has not returned yet.
func (s Subscription) ClearError() {
	s.validControl().clearError()
}

func (s Subscription) validControl() subscriptionControl {
	if s.control == nil {
		panic("blackboard: invalid zero-value Subscription")
	}

	return s.control
}

func (s *subscriptionState[F]) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *subscriptionState[F]) cancel() {
	h := s.history
	h.mu.Lock()
	defer h.mu.Unlock()

	if s.canceled {
		return
	}

	s.canceled = true
	delete(h.subscriptions, s)
	s.signal()
}

func (s *subscriptionState[F]) err() error {
	s.history.mu.Lock()
	defer s.history.mu.Unlock()

	return s.failure
}

func (s *subscriptionState[F]) clearError() {
	h := s.history
	h.mu.Lock()
	defer h.mu.Unlock()

	if s.canceled || s.failure == nil {
		return
	}

	s.failure = nil
	s.signal()
}

func (s *subscriptionState[F]) run() {
	defer func() {
		s.callback = nil
		s.filter = nil
		s.whenComplete = nil
		s.whenCancelled = nil
		s.onError = nil
		s.afterCancelation = nil
	}()

	for {
		entry, ok := s.nextItem()
		if !ok || !s.deliver(entry) {
			break
		}
	}

	if s.afterCancelation != nil {
		s.afterCancelation()
	}
}

func (s *subscriptionState[F]) nextItem() (item[F], bool) {
	h := s.history
	for {
		h.mu.Lock()
		if s.canceled {
			h.mu.Unlock()

			return item[F]{}, false
		}

		if s.failure != nil || s.itemIndex == len(h.items) {
			h.mu.Unlock()
			<-s.wake

			continue
		}

		entry := h.items[s.itemIndex]
		s.itemIndex++
		h.mu.Unlock()

		return entry, true
	}
}

func (s *subscriptionState[F]) deliver(entry item[F]) bool {
	switch entry.kind {
	case itemKindCompletion:
		if s.whenComplete != nil {
			s.whenComplete(entry.sourceName)
		}

		return true
	case itemKindCancellation:
		if s.whenCancelled != nil {
			s.whenCancelled(entry.sourceName)
		}

		return true
	case itemKindFact:
		return s.deliverFact(entry.fact)
	default:
		panic(fmt.Sprintf("blackboard: invalid history item kind %q", entry.kind))
	}
}

func (s *subscriptionState[F]) deliverFact(fact F) bool {
	if s.filter != nil {
		if !s.filter(fact) {
			return true
		}

		s.history.mu.Lock()
		canceled := s.canceled
		s.history.mu.Unlock()

		if canceled {
			return false
		}
	}

	if err := s.callback(fact); err != nil {
		s.handleError(err)
	}

	return true
}

func (s *subscriptionState[F]) handleError(err error) {
	if s.onError != nil {
		switch result := s.onError(err); result {
		case ContinueSubscription:
			return
		case PauseSubscription:
		default:
			panic(fmt.Sprintf("blackboard: invalid subscription error handler result %q", result))
		}
	}

	s.history.mu.Lock()
	s.failure = err
	s.history.mu.Unlock()
}
