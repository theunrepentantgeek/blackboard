package blackboard

import "errors"

// ErrSourceClosed is returned when posting through a closed source.
var ErrSourceClosed = errors.New("blackboard: source is closed")

// Source is an independently owned producer for one exact type on one board.
// Copies share one lifetime. Construct sources with Blackboard.Open; the zero
// value is invalid. The owner must Close the source when finished.
type Source[T any] struct {
	state *sourceState[T]
}

type sourceState[T any] struct {
	history *history[T]
	closed  bool
}

// Open registers a source for the exact type argument T without adding history.
// Sources intended to share a completion boundary must overlap their lifetimes:
// register them before starting work that might close the last source.
// Fresh sources can open after earlier ones close; retained history is preserved.
// Open is safe concurrently and does not wait for subscription work.
func (b *Blackboard) Open[T any]() Source[T] {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.openSources++
	return Source[T]{state: &sourceState[T]{history: h}}
}

// Post appends a fact to the source's exact-type history using ordinary Go
// assignment, preserving duplicates, nils, and zero values.
// It returns ErrSourceClosed without appending if this source is closed, even
// after another source opens. Post is safe concurrently with Close and does not
// execute or wait for subscription work. A zero-value source panics synchronously.
func (s Source[T]) Post(message T) error {
	state := s.validState()
	h := state.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if state.closed {
		return ErrSourceClosed
	}
	h.append(item[T]{kind: itemKindFact, fact: message})
	return nil
}

// Close permanently closes only this source, once across all handle copies.
// Closing the last open source records an ordered completion boundary, including
// for an empty lifetime. Subscriptions replay every boundary and remain active
// until canceled; a boundary does not prohibit later facts or new sources.
// Close is idempotent and safe concurrently. It does not execute or wait for
// subscription work. A zero-value source panics synchronously.
func (s Source[T]) Close() {
	state := s.validState()
	h := state.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if state.closed {
		return
	}
	state.closed = true
	h.openSources--
	if h.openSources == 0 {
		h.append(item[T]{kind: itemKindCompletion})
	}
}

func (s Source[T]) validState() *sourceState[T] {
	if s.state == nil {
		panic("blackboard: invalid zero-value Source")
	}
	return s.state
}
