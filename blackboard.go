package blackboard

import (
	"reflect"
	"sync"
)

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
// Post is safe for concurrent use.
func (b *Blackboard) Post[T any](message T) {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = append(h.entries, message)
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
	subscriptions map[*subscriptionState[T]]struct{}
}
