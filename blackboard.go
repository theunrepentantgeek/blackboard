package blackboard

import (
	"errors"
	"reflect"
	"sync"
)

// ErrSourcesOpen is returned by direct board posting while sources for that
// exact type are open. Post through an open source instead.
var ErrSourcesOpen = errors.New("blackboard: message type has open sources")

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
// Post returns ErrSourcesOpen without appending while any source for T is open.
// With no open sources, posting is allowed and creates no completion boundary.
// Post is safe for concurrent use with all board and source operations.
func (b *Blackboard) Post[T any](message T) error {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.openSources != 0 {
		return ErrSourcesOpen
	}
	h.append(message)
	return nil
}

// Query returns matching retained entries of the exact type argument T,
// preserving append order and duplicates across source lifetimes.
// Completion boundaries are neither returned nor passed to predicate.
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
	size := 0
	for _, segment := range h.segments {
		size += len(segment)
	}
	candidates := make([]T, 0, size)
	for _, segment := range h.segments {
		candidates = append(candidates, segment...)
	}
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
	h := &history[T]{
		segments:      []segment[T]{nil},
		subscriptions: make(map[*subscriptionState[T]]struct{}),
	}
	b.histories[key] = h
	return h
}

type segment[T any] []T

type history[T any] struct {
	mu            sync.Mutex
	segments      []segment[T]
	openSources   int
	subscriptions map[*subscriptionState[T]]struct{}
}

// append and signal require the history mutex.
func (h *history[T]) append(message T) {
	tail := len(h.segments) - 1
	h.segments[tail] = append(h.segments[tail], message)
	h.signal()
}

func (h *history[T]) signal() {
	for sub := range h.subscriptions {
		sub.signal()
	}
}
