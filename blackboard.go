package blackboard

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
)

// ErrSourcesOpen is the panic value for direct posting after a source for the
// exact type has been registered, even if all sources have closed.
var ErrSourcesOpen = errors.New("blackboard: fact type has registered sources")

// Blackboard retains typed knowledge for one application-defined cause.
// Construct it with NewBlackBoard; the zero value and nil receiver are invalid.
// A Blackboard must not be copied.
type Blackboard struct {
	mu              sync.Mutex
	histories       map[reflect.Type]any
	claimsMu        sync.RWMutex
	claims          map[string]struct{}
	standaloneNames sync.Map
}

// NewBlackBoard creates an empty, independent board.
func NewBlackBoard() *Blackboard {
	return &Blackboard{histories: make(map[reflect.Type]any)}
}

// Post appends a fact under its exact type argument F.
// Facts are retained for the board's lifetime without eviction or persistence.
// Posting uses ordinary Go assignment: referenced data is not deep-copied.
// Callers must synchronize subsequent mutation of shared referenced data.
// Post panics with ErrSourcesOpen without appending once any source for F has been
// registered. Before that, direct posting creates no source boundary.
// A post ordered after a concurrent registration for F also panics.
// An invalid board panics synchronously.
func (b *Blackboard) Post[F any](fact F) {
	h := b.history[F]()
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(h.sourceNames) != 0 {
		panic(ErrSourcesOpen)
	}

	h.append(item[F]{kind: itemKindFact, fact: fact})
}

// All returns a slice containing all retained facts of the exact type argument F
// at the time of the snapshot, in append order with duplicates preserved across
// source lifetimes. Source completion and cancellation boundaries are not returned.
// The result has independent slice storage, but referenced data is not deep-copied.
// Callers must synchronize mutation of shared referenced data.
// All does not consume history or change subscription progress.
// An invalid board panics synchronously.
// All is safe for concurrent use with other board and subscription operations.
func (b *Blackboard) All[F any]() []F {
	return b.history[F]().snapshotFacts()
}

// Query returns matching retained entries of the exact type argument F,
// preserving append order and duplicates across source lifetimes.
// Source completion and cancellation boundaries are neither returned nor passed to predicate.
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

	candidates := b.history[F]().snapshotFacts()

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
	b.validate()

	b.mu.Lock()
	defer b.mu.Unlock()

	key := reflect.TypeFor[F]()
	if existing, ok := b.histories[key]; ok {
		return existing.(*history[F]) //nolint:revive // The map key is the history's exact fact type.
	}

	h := &history[F]{
		subscriptions: make(map[*subscriptionState[F]]struct{}),
	}
	b.histories[key] = h

	return h
}

func (b *Blackboard) validate() {
	if b == nil {
		panic("blackboard: nil Blackboard")
	}

	if b.histories == nil {
		panic("blackboard: use NewBlackBoard to construct a Blackboard")
	}
}

type itemKind string

const (
	itemKindFact         itemKind = "Fact"
	itemKindCompletion   itemKind = "Completion"
	itemKindCancellation itemKind = "Cancellation"
)

type item[F any] struct {
	kind       itemKind
	fact       F
	sourceName string
}

type history[F any] struct {
	mu            sync.Mutex
	items         []item[F]
	sourceNames   map[string]struct{}
	subscriptions map[*subscriptionState[F]]struct{}
}

func (h *history[F]) snapshotFacts() []F {
	h.mu.Lock()
	defer h.mu.Unlock()

	facts := make([]F, 0, len(h.items))
	for _, entry := range h.items {
		switch entry.kind {
		case itemKindFact:
			facts = append(facts, entry.fact)
		case itemKindCompletion, itemKindCancellation:
		default:
			panic(fmt.Sprintf("blackboard: invalid history item kind %q", entry.kind))
		}
	}

	return facts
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
