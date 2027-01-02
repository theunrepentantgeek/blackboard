package blackboard

import (
	"errors"
	"reflect"

	"github.com/rotisserie/eris"
)

// ErrSourceClosed indicates posting through a closed source or using a closed
// connector to post or connect.
var ErrSourceClosed = errors.New("blackboard: source is closed")

// ErrSourceNameEmpty indicates an attempt to open a source or connector without a name.
var ErrSourceNameEmpty = errors.New("blackboard: source name is empty")

// ErrSourceNameInUse indicates a clash with a registered source or connector claim.
var ErrSourceNameInUse = errors.New("blackboard: source name is already registered")

// Source is an independently owned producer for one exact type on one board.
// Copies share one lifetime. Construct sources with Blackboard.Open; the zero
// value is invalid. The owner must call Complete or Cancel when finished.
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
// lifetime, including after closure, and must not be claimed by a connector.
// It returns an error matching ErrSourceNameEmpty or ErrSourceNameInUse without
// registering a source on invalid input.
// Fresh names can open after earlier sources close; retained history is preserved.
// Open is safe concurrently and does not wait for subscription work.
func (b *Blackboard) Open[F any](name string) (Source[F], error) {
	b.validate()

	if name == "" {
		return Source[F]{}, ErrSourceNameEmpty
	}

	// Keep the claim check and registration ordered with OpenConnector.
	b.claimsMu.RLock()
	defer b.claimsMu.RUnlock()

	if _, exists := b.claims[name]; exists {
		return Source[F]{}, eris.Wrapf(
			ErrSourceNameInUse, "open source %q for %v: name claimed by a connector", name, reflect.TypeFor[F](),
		)
	}

	h := b.history[F]()
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, exists := h.sourceNames[name]; exists {
		return Source[F]{}, ErrSourceNameInUse
	}

	b.standaloneNames.LoadOrStore(name, struct{}{})

	return h.registerSource(name), nil
}

// registerSource requires the history mutex and a name not used in this history.
func (h *history[F]) registerSource(name string) Source[F] {
	if h.sourceNames == nil {
		h.sourceNames = make(map[string]struct{})
	}

	h.sourceNames[name] = struct{}{}

	return Source[F]{state: &sourceState[F]{history: h, name: name}}
}

// Post appends a fact to the source's exact-type history using ordinary Go
// assignment, preserving duplicates, nils, and zero values.
// It panics with ErrSourceClosed without appending if this source is closed, even
// after another source opens. Finish posting before calling Complete or Cancel:
// a post ordered after a concurrent terminal call also panics. Post does not
// execute or wait for subscription work. A zero-value source panics synchronously.
func (s Source[F]) Post(fact F) {
	state := s.validState()
	h := state.history
	h.mu.Lock()
	defer h.mu.Unlock()

	if state.closed {
		panic(ErrSourceClosed)
	}

	h.append(item[F]{kind: itemKindFact, fact: fact})
}

// Complete permanently closes only this source and records its named success
// boundary, even if it posted no facts. The first call to Complete or Cancel wins
// across all copies of the source. Complete is safe concurrently and does not
// execute or wait for subscription work. A zero-value source panics synchronously.
func (s Source[F]) Complete() {
	s.terminate(itemKindCompletion)
}

// Cancel permanently closes only this source and records its named cancellation
// boundary without removing any facts. The first call to Complete or Cancel wins
// across all copies of the source. Cancel is safe concurrently and does not
// execute or wait for subscription work. A zero-value source panics synchronously.
func (s Source[F]) Cancel() {
	s.terminate(itemKindCancellation)
}

func (s Source[F]) terminate(kind itemKind) {
	state := s.validState()
	h := state.history
	h.mu.Lock()
	defer h.mu.Unlock()

	if state.closed {
		return
	}

	state.closed = true
	h.append(item[F]{kind: kind, sourceName: state.name})
}

func (s Source[F]) validState() *sourceState[F] {
	if s.state == nil {
		panic("blackboard: invalid zero-value Source")
	}

	return s.state
}
