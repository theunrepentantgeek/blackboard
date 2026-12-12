package blackboard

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
	history  *history[T]
	callback func(T) error
	filter   func(T) bool
	wake     chan struct{}
	cursor   int
	canceled bool
	failure  error
}

// Subscribe starts asynchronous, serial processing of all retained and future
// messages posted under the exact type argument T. Historical processing does
// not require another post, and can begin before Subscribe returns.
// A nil callback or invalid board panics synchronously without starting a worker.
func (b *Blackboard) Subscribe[T any](callback func(T) error) Subscription {
	return b.subscribe(callback, nil)
}

// SubscribeWithFilter processes an entry only when filter accepts it.
// The predicate runs once per entry, before its callback, on the same worker.
// Rejected entries advance only this subscription; retained history is unchanged.
// A nil callback, nil filter, or invalid board panics synchronously.
func (b *Blackboard) SubscribeWithFilter[T any](callback func(T) error, filter func(T) bool) Subscription {
	if filter == nil {
		panic("blackboard: nil subscription filter")
	}
	return b.subscribe(callback, filter)
}

func (b *Blackboard) subscribe[T any](callback func(T) error, filter func(T) bool) Subscription {
	if callback == nil {
		panic("blackboard: nil subscription callback")
	}
	h := b.history[T]()
	state := &subscriptionState[T]{
		history:  h,
		callback: callback,
		filter:   filter,
		wake:     make(chan struct{}, 1),
	}
	h.mu.Lock()
	h.subscriptions[state] = struct{}{}
	h.mu.Unlock()
	state.signal()
	go state.run()
	return Subscription{control: state}
}

// Cancel permanently stops the subscription without waiting for user code.
// A callback admitted before cancellation can finish. Admission is its logical
// start, even if scheduling delays entry into user code. No later callback is
// admitted. Cancel is idempotent and safe to call from the callback itself.
func (s Subscription) Cancel() {
	s.validControl().cancel()
}

// Error returns the most recent uncleared callback error, or nil.
// A callback error pauses processing of later entries on this subscription.
// Cancellation preserves stored errors, and an already admitted callback can
// still report its error after cancellation.
func (s Subscription) Error() error {
	return s.validControl().err()
}

// ClearError clears a stored error and resumes after the failed entry.
// The failed entry is not replayed, and no new post is needed to resume.
// It has no effect when no error is stored or the subscription is canceled.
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
	}()
	h := s.history
	for {
		h.mu.Lock()
		if s.canceled {
			h.mu.Unlock()
			return
		}
		if s.failure != nil || s.cursor == len(h.entries) {
			h.mu.Unlock()
			<-s.wake
			continue
		}
		message := h.entries[s.cursor]
		s.cursor++
		h.mu.Unlock()

		if s.filter != nil {
			if !s.filter(message) {
				continue
			}
			h.mu.Lock()
			canceled := s.canceled
			h.mu.Unlock()
			if canceled {
				return
			}
		}

		if err := s.callback(message); err != nil {
			h.mu.Lock()
			s.failure = err
			h.mu.Unlock()
		}
	}
}
