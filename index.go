package blackboard

import (
	"fmt"
	"slices"
	"sync"
)

// Index is an optional keyed view of the retained facts of one exact type on
// one board. Construct it with Blackboard.CreateIndex and share the returned
// pointer; copies of the pointer share one derived view. The Index value must
// not be copied, and its zero value and nil pointer are invalid.
//
// An index catches up on demand, reusing previously indexed facts. Concurrent
// lookups may extract the same not-yet-indexed fact more than once. The board
// does not reference indexes, so there is nothing to cancel; dropping every
// pointer lets the derived view be reclaimed. Retaining a pointer retains the
// board's history for that type.
type Index[F any, K comparable] struct {
	mu        sync.Mutex
	history   *history[F]
	keyFn     func(F) K
	itemIndex int
	entries   map[K][]indexedFact[F]
}

type indexedFact[F any] struct {
	position int
	fact     F
}

// CreateIndex creates an independent index of the retained facts of the exact
// type argument F, keyed by keyFn. Creation does not call keyFn, add history,
// or start a worker. Each call creates a separate derived view with its own
// memory, so create an index once and reuse it for repeated lookups; a single
// lookup through a throwaway index is better served by Query.
//
// keyFn must return the same key for a fact every time; callers must keep the
// data it reads stable and synchronize mutation of shared referenced data and
// callback state. Concurrent lookups may call keyFn concurrently and may call it
// more than once for the same fact, so side effects must tolerate retries.
// Keys use Go map equality: interface keys must hold comparable dynamic values
// (otherwise the extraction panics), and non-reflexive keys such as NaN never
// match a lookup. keyFn receives nil and zero-value facts like any other fact.
//
// A nil keyFn or invalid board panics synchronously.
func (b *Blackboard) CreateIndex[F any, K comparable](keyFn func(F) K) *Index[F, K] {
	if keyFn == nil {
		panic("blackboard: nil index key function")
	}

	return &Index[F, K]{
		history: b.history[F](),
		keyFn:   keyFn,
		entries: make(map[K][]indexedFact[F]),
	}
}

// Lookup returns every retained fact whose key equals key, in append order and
// preserving duplicates across source lifetimes. Source completion and
// cancellation boundaries are neither passed to the key function nor returned.
// When nothing matches, the result has length zero.
//
// Each call captures a fixed snapshot of history: facts accepted before the call
// begins are included, posts that overlap the capture are included at most
// once, and later posts are excluded until a subsequent call. An empty result
// describes only that snapshot; it does not mean producers have finished. Use
// source outcome notifications to observe individual producer lifetimes.
//
// The result has independent slice storage, but referenced data is shared with
// posted values; callers must synchronize its mutation.
//
// The key function runs on the caller's goroutine outside library locks, so
// posts, queries, sources, subscriptions, and other lookups do not wait for
// key extraction. Concurrent lookups can invoke it concurrently and more than
// once for a fact. Nested lookups are supported when their key-function
// dependencies terminate; the library does not detect recursive cycles. Key
// function panics propagate; the index remains consistent and a later call
// retries an unindexed fact.
// A nil or zero-value index panics synchronously.
func (i *Index[F, K]) Lookup(key K) []F {
	i.validate()

	return i.lookupSnapshot(key)
}

// GetByKey returns the fact matching key and true when exactly one retained fact
// in its snapshot matches. When no fact or more than one fact matches,
// including repeated identical posts, it returns the zero value of F and false;
// use Lookup to distinguish those cases. GetByKey otherwise behaves as Lookup.
func (i *Index[F, K]) GetByKey(key K) (F, bool) {
	i.validate()
	end := i.catchUp()

	i.mu.Lock()
	defer i.mu.Unlock()

	entries := i.entries[key]
	if len(entries) > 0 && entries[0].position < end &&
		(len(entries) == 1 || entries[1].position >= end) {
		return entries[0].fact, true
	}

	var zero F

	return zero, false
}

func (i *Index[F, K]) validate() {
	if i == nil {
		panic("blackboard: nil Index")
	}

	if i.history == nil {
		panic("blackboard: use Blackboard.CreateIndex to construct an Index")
	}
}

func (i *Index[F, K]) lookupSnapshot(key K) []F {
	end := i.catchUp()

	i.mu.Lock()
	defer i.mu.Unlock()

	entries := i.entries[key]
	if len(entries) == 0 {
		return nil
	}

	matches := make([]F, 0, len(entries))

	for _, entry := range entries {
		if entry.position >= end {
			break
		}

		matches = append(matches, entry.fact)
	}

	return matches
}

func (i *Index[F, K]) catchUp() int {
	start, pending := i.pending()
	end := start + len(pending)

	for offset, entry := range pending {
		position := start + offset

		i.mu.Lock()
		indexed := i.itemIndex > position
		i.mu.Unlock()

		if indexed {
			continue
		}

		switch entry.kind {
		case itemKindFact:
			i.commit(position, entry, i.keyFn(entry.fact))
		case itemKindCompletion, itemKindCancellation:
			var boundaryKey K
			i.commit(position, entry, boundaryKey)
		default:
			panic(fmt.Sprintf("blackboard: invalid history item kind %q", entry.kind))
		}
	}

	return end
}

func (i *Index[F, K]) pending() (int, []item[F]) {
	i.mu.Lock()
	defer i.mu.Unlock()

	h := i.history
	h.mu.Lock()
	defer h.mu.Unlock()

	pending := slices.Clone(h.items[i.itemIndex:])

	return i.itemIndex, pending
}

func (i *Index[F, K]) commit(position int, entry item[F], key K) {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.itemIndex != position {
		return
	}

	if entry.kind == itemKindFact {
		i.entries[key] = append(i.entries[key], indexedFact[F]{position: position, fact: entry.fact})
	}

	i.itemIndex++
}
