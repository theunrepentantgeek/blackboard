package blackboard

import "errors"

// ErrSourceClosed is returned when posting through a closed source.
var ErrSourceClosed = errors.New("blackboard: source is closed")

// ErrSourceNameEmpty is returned when opening a source without a name.
var ErrSourceNameEmpty = errors.New("blackboard: source name is empty")

// ErrSourceNameInUse is returned when a source name has already been registered.
var ErrSourceNameInUse = errors.New("blackboard: source name is already registered")

// Source is an independently owned producer for one exact type on one board.
// Copies share one lifetime. Construct sources with Blackboard.Open; the zero
// value is invalid. The owner must Close the source when finished.
type Source[F any] struct {
	state *sourceState[F]
}

type sourceState[F any] struct {
	history *history[F]
	name    string
	closed  bool
}

// Open registers a named source for the exact type argument F without adding
// history. Names must be non-empty and unique for that type and board for its
// lifetime, including after closure. It returns ErrSourceNameEmpty or
// ErrSourceNameInUse without registering a source on invalid input.
// Fresh names can open after earlier sources close; retained history is preserved.
// Open is safe concurrently and does not wait for subscription work.
func (b *Blackboard) Open[F any](name string) (Source[F], error) {
	h := b.history[F]()
	h.mu.Lock()
	defer h.mu.Unlock()

	if name == "" {
		return Source[F]{}, ErrSourceNameEmpty
	}

	if _, exists := h.sourceNames[name]; exists {
		return Source[F]{}, ErrSourceNameInUse
	}

	if h.sourceNames == nil {
		h.sourceNames = make(map[string]struct{})
	}

	h.sourceNames[name] = struct{}{}

	return Source[F]{state: &sourceState[F]{history: h, name: name}}, nil
}

// Post appends a fact to the source's exact-type history using ordinary Go
// assignment, preserving duplicates, nils, and zero values.
// It returns ErrSourceClosed without appending if this source is closed, even
// after another source opens. Post is safe concurrently with Close and does not
// execute or wait for subscription work. A zero-value source panics synchronously.
func (s Source[F]) Post(fact F) error {
	state := s.validState()
	h := state.history
	h.mu.Lock()
	defer h.mu.Unlock()

	if state.closed {
		return ErrSourceClosed
	}

	h.append(item[F]{kind: itemKindFact, fact: fact})

	return nil
}

// Close permanently closes only this source, once across all handle copies.
// Each closure records a named, ordered completion boundary, including for an
// empty lifetime. Subscriptions replay every boundary and remain active
// until canceled; a boundary does not prohibit later facts or new sources.
// Close is idempotent and safe concurrently. It does not execute or wait for
// subscription work. A zero-value source panics synchronously.
func (s Source[F]) Close() {
	state := s.validState()
	h := state.history
	h.mu.Lock()
	defer h.mu.Unlock()

	if state.closed {
		return
	}

	state.closed = true
	completion := item[F]{kind: itemKindCompletion, sourceName: state.name}
	h.append(completion)
}

func (s Source[F]) validState() *sourceState[F] {
	if s.state == nil {
		panic("blackboard: invalid zero-value Source")
	}

	return s.state
}
