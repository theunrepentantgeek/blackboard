package blackboard

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
)

// ErrSourcesOpen is returned by direct board posting while sources for that
// exact type are open. Post through an open source instead.
var ErrSourcesOpen = errors.New("blackboard: fact type has open sources")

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

// Post appends a fact under its exact type argument F.
// Facts are retained for the board's lifetime without eviction or persistence.
// Posting uses ordinary Go assignment: referenced data is not deep-copied.
// Callers must synchronize subsequent mutation of shared referenced data.
// Post returns ErrSourcesOpen without appending while any source for F is open.
// With no open sources, posting is allowed and creates no completion boundary.
// Post is safe for concurrent use with all board and source operations.
func (b *Blackboard) Post[F any](fact F) error {
	h := b.history[F]()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.openSources != 0 {
		return ErrSourcesOpen
	}
	h.append(item[F]{kind: itemKindFact, fact: fact})
	return nil
}

// Query returns matching retained entries of the exact type argument F,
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
func (b *Blackboard) Query[F any](predicate func(F) bool) []F {
	if predicate == nil {
		panic("blackboard: nil query predicate")
	}
	h := b.history[F]()
	h.mu.Lock()
	candidates := make([]F, 0, len(h.items))
	for _, entry := range h.items {
		switch entry.kind {
		case itemKindFact:
			candidates = append(candidates, entry.fact)
		case itemKindCompletion:
		default:
			h.mu.Unlock()
			panic(fmt.Sprintf("blackboard: invalid history item kind %q", entry.kind))
		}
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

func (b *Blackboard) history[F any]() *history[F] {
	if b == nil {
		panic("blackboard: nil Blackboard")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.histories == nil {
		panic("blackboard: use NewBlackBoard to construct a Blackboard")
	}
	key := reflect.TypeFor[F]()
	if existing, ok := b.histories[key]; ok {
		return existing.(*history[F])
	}
	h := &history[F]{
		subscriptions: make(map[*subscriptionState[F]]struct{}),
	}
	b.histories[key] = h
	return h
}

type itemKind string

const (
	itemKindFact       itemKind = "Fact"
	itemKindCompletion itemKind = "Completion"
)

type item[F any] struct {
	kind itemKind
	fact F
}

type history[F any] struct {
	mu            sync.Mutex
	items         []item[F]
	openSources   int
	subscriptions map[*subscriptionState[F]]struct{}
}

// append and signal require the history mutex.
func (h *history[F]) append(entry item[F]) {
	h.items = append(h.items, entry)
	h.signal()
}

func (h *history[F]) signal() {
	for sub := range h.subscriptions {
		sub.signal()
	}
}
