package blackboard

import (
	"errors"
	"reflect"
	"slices"
	"sync"
)

// ErrTypeComplete is returned when posting to a completed message type.
var ErrTypeComplete = errors.New("blackboard: message type is complete")

// Blackboard retains typed knowledge for one application-defined cause.
// Construct it with NewBlackBoard; the zero value and nil receiver are invalid.
// A Blackboard must not be copied.
type Blackboard struct {
	mu        sync.Mutex
	histories map[reflect.Type]any
}

// NewBlackBoard creates an empty, independent board.
func NewBlackBoard() *Blackboard {
	return &Blackboard{histories: make(map[reflect.Type]any)}
}

// Post appends a message under its exact type argument T.
// Messages are retained for the board's lifetime without eviction or persistence.
// Posting uses ordinary Go assignment: referenced data is not deep-copied.
// Callers must synchronize subsequent mutation of shared referenced data.
// Post returns ErrTypeComplete without appending if T has been completed.
// Post is safe for concurrent use, including with Complete.
func (b *Blackboard) Post[T any](message T) error {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.complete {
		return ErrTypeComplete
	}
	h.entries = append(h.entries, message)
	for sub := range h.subscriptions {
		sub.signal()
	}
	return nil
}

// Query returns matching retained entries of the exact type argument T,
// preserving append order and duplicates, including after T is completed.
// It copies candidates under the history lock, then evaluates predicate once per
// candidate, serially on the calling goroutine, outside library locks.
// Posts after the snapshot are excluded, including posts made by predicate.
// The result has independent slice storage, but referenced data is not deep-copied.
// Callers must synchronize mutation of shared referenced data and predicate state.
// Query does not consume history or change subscription progress.
// A nil predicate or invalid board panics synchronously; predicate panics propagate.
// Query is safe for concurrent use with other board and subscription operations.
func (b *Blackboard) Query[T any](predicate func(T) bool) []T {
	if predicate == nil {
		panic("blackboard: nil query predicate")
	}
	h := b.history[T]()
	h.mu.Lock()
	candidates := slices.Clone(h.entries)
	h.mu.Unlock()

	matches := candidates[:0]
	for _, candidate := range candidates {
		if predicate(candidate) {
			matches = append(matches, candidate)
		}
	}
	clear(candidates[len(matches):])
	return matches
}

// Complete permanently seals the exact type argument T on this board.
// It preserves retained history, including for late subscribers, and seals types
// with no entries. Repeated calls have no effect. Other types remain open.
// Subscriptions drain retained entries, then finish independently.
// Complete is safe for concurrent use and does not wait for subscription work.
func (b *Blackboard) Complete[T any]() {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.complete {
		return
	}
	h.complete = true
	for sub := range h.subscriptions {
		sub.signal()
	}
}

func (b *Blackboard) history[T any]() *history[T] {
	if b == nil {
		panic("blackboard: nil Blackboard")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.histories == nil {
		panic("blackboard: use NewBlackBoard to construct a Blackboard")
	}
	key := reflect.TypeFor[T]()
	if existing, ok := b.histories[key]; ok {
		return existing.(*history[T])
	}
	h := &history[T]{subscriptions: make(map[*subscriptionState[T]]struct{})}
	b.histories[key] = h
	return h
}

type history[T any] struct {
	mu            sync.Mutex
	entries       []T
	complete      bool
	subscriptions map[*subscriptionState[T]]struct{}
}
