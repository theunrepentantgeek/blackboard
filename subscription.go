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

type subscriptionState[T any] struct {
	history          *history[T]
	callback         func(T) error
	filter           func(T) bool
	whenComplete     func()
	onError          func(error) ErrorResult
	afterCancelation func()
	wake             chan struct{}
	itemIndex        int
	canceled         bool
	failure          error
}

// Subscribe starts asynchronous, serial processing of all retained and future
// messages posted under the exact type argument T. Historical processing does
// not require another post, and can begin before Subscribe returns.
// Each retained completion boundary invokes the optional completion callback
// after earlier facts and errors are processed. Boundaries do not terminate the
// subscription; its owner must call Cancel, including after completion callbacks.
// Options configure filtering, completion, error handling, and cancellation
// notification. By default every entry is eligible for delivery and callback
// errors pause processing.
// A nil callback, nil option, mismatched filter type, or invalid board panics
// synchronously without starting a worker.
func (b *Blackboard) Subscribe[T any](callback func(T) error, options ...SubscriptionOption) Subscription {
	if callback == nil {
		panic("blackboard: nil subscription callback")
	}
	cfg := config{
		messageType: reflect.TypeFor[T](),
	}
	for _, option := range options {
		if option == nil {
			// A nil option is a development error, not a runtime failure.
			panic("blackboard: nil subscription option")
		}
		option(&cfg)
	}
	var filter func(T) bool
	if cfg.filter != nil {
		var ok bool
		filter, ok = cfg.filter.(func(T) bool)
		if !ok {
			panic("blackboard: subscription filter type does not match message type")
		}
	}
	h := b.history[T]()
	state := &subscriptionState[T]{
		history:          h,
		callback:         callback,
		filter:           filter,
		whenComplete:     cfg.whenComplete,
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
// A message or completion callback admitted before cancellation can finish.
// Admission is its logical start, even if scheduling delays entry into user code.
// An admitted message callback still invokes its error handler if it fails.
// No later message or completion callback is admitted. Cancel is idempotent
// and safe to call from a callback or error handler. It does not wait for an
// AfterCancelation callback.
func (s Subscription) Cancel() {
	s.validControl().cancel()
}

// Error returns the stored, uncleared message callback error, or nil.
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

func (s *subscriptionState[T]) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *subscriptionState[T]) cancel() {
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

func (s *subscriptionState[T]) err() error {
	s.history.mu.Lock()
	defer s.history.mu.Unlock()
	return s.failure
}

func (s *subscriptionState[T]) clearError() {
	h := s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if s.canceled || s.failure == nil {
		return
	}
	s.failure = nil
	s.signal()
}

func (s *subscriptionState[T]) run() {
	defer func() {
		s.callback = nil
		s.filter = nil
		s.whenComplete = nil
		s.onError = nil
		s.afterCancelation = nil
	}()
	h := s.history
	for {
		h.mu.Lock()
		if s.canceled {
			h.mu.Unlock()
			break
		}
		if s.failure != nil {
			h.mu.Unlock()
			<-s.wake
			continue
		}
		if s.itemIndex == len(h.items) {
			h.mu.Unlock()
			<-s.wake
			continue
		}
		entry := h.items[s.itemIndex]
		s.itemIndex++
		h.mu.Unlock()

		switch entry.kind {
		case itemKindCompletion:
			if s.whenComplete != nil {
				s.whenComplete()
			}
			continue
		case itemKindFact:
		default:
			panic(fmt.Sprintf("blackboard: invalid history item kind %q", entry.kind))
		}
		message := entry.fact

		if s.filter != nil {
			if !s.filter(message) {
				continue
			}
			h.mu.Lock()
			canceled := s.canceled
			h.mu.Unlock()
			if canceled {
				break
			}
		}

		if err := s.callback(message); err != nil {
			if s.onError != nil {
				switch result := s.onError(err); result {
				case ContinueSubscription:
					continue
				case PauseSubscription:
				default:
					panic(fmt.Sprintf("blackboard: invalid subscription error handler result %q", result))
				}
			}
			h.mu.Lock()
			s.failure = err
			h.mu.Unlock()
		}
	}
	if s.afterCancelation != nil {
		s.afterCancelation()
	}
}
