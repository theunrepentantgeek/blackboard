package blackboard

import (
	"slices"
	"sync"
)

// Index is an optional keyed view of the retained facts of one exact type on
// one board. Construct it with Blackboard.CreateIndex and share the returned
// pointer; copies of the pointer share one derived view. The Index value must
// not be copied, and its zero value and nil pointer are invalid.
//
// An index catches up on demand: each Lookup or GetByKey extracts keys only for
// facts retained since the previous call through the same index. The board does
// not reference indexes, so there is nothing to cancel; dropping every pointer
// lets the derived view be reclaimed. Retaining a pointer retains the board's
// history for that type.
type Index[T any, K comparable] struct {
	mu      sync.Mutex
	history *history[T]
	keyFn   func(T) K
	// segmentIndex and factIndex identify the first unindexed fact.
	segmentIndex int
	factIndex    int
	entries      map[K][]T
}

// CreateIndex creates an independent index of the retained facts of the exact
// type argument T, keyed by keyFn. Creation does not call keyFn, add history,
// or start a worker. Each call creates a separate derived view with its own
// memory, so create an index once and reuse it for repeated lookups; a single
// lookup through a throwaway index is better served by Query.
//
// keyFn must return the same key for a fact every time; callers must keep the
// data it reads stable and synchronize mutation of shared referenced data.
// Keys use Go map equality: interface keys must hold comparable dynamic values
// (otherwise the extraction panics), and non-reflexive keys such as NaN never
// match a lookup. keyFn receives nil and zero-value facts like any other fact.
//
// A nil keyFn or invalid board panics synchronously.
func (b *Blackboard) CreateIndex[T any, K comparable](keyFn func(T) K) *Index[T, K] {
	if keyFn == nil {
		panic("blackboard: nil index key function")
	}
	return &Index[T, K]{
		history: b.history[T](),
		keyFn:   keyFn,
		entries: make(map[K][]T),
	}
}

// Lookup returns every retained fact whose key equals key, in append order and
// preserving duplicates across source lifetimes. Completion boundaries are
// neither passed to the key function nor returned. When nothing matches, the
// result has length zero.
//
// Each call captures a fixed snapshot of history: facts accepted before the call
// begins are included, posts that overlap the capture are included at most
// once, and later posts are excluded until a subsequent call. An empty result
// describes only that snapshot; it does not mean producers have finished. Use
// source completion boundaries to establish that.
//
// The result has independent slice storage, but referenced data is shared with
// posted values; callers must synchronize its mutation.
//
// Calls through one index are serialized and the key function runs on the
// caller's goroutine outside the history lock, so posts, queries, sources, and
// subscriptions are not blocked by key extraction. The key function must not
// call Lookup or GetByKey on the same index. Key function panics propagate; the
// index remains consistent and a later call retries the failed fact.
// A nil or zero-value index panics synchronously.
func (i *Index[T, K]) Lookup(key K) []T {
	i.validate()
	i.mu.Lock()
	defer i.mu.Unlock()
	i.catchUp()
	return slices.Clone(i.entries[key])
}

// GetByKey returns the fact matching key and true when exactly one retained fact
// in its snapshot matches. When no fact or more than one fact matches,
// including repeated identical posts, it returns the zero value of T and false;
// use Lookup to distinguish those cases. GetByKey otherwise behaves as Lookup.
func (i *Index[T, K]) GetByKey(key K) (T, bool) {
	i.validate()
	i.mu.Lock()
	defer i.mu.Unlock()
	i.catchUp()
	if matches := i.entries[key]; len(matches) == 1 {
		return matches[0], true
	}
	var zero T
	return zero, false
}

func (i *Index[T, K]) validate() {
	if i == nil {
		panic("blackboard: nil Index")
	}
	if i.history == nil {
		panic("blackboard: use Blackboard.CreateIndex to construct an Index")
	}
}

type indexChunk[T any] struct {
	segmentIndex int
	factIndex    int
	facts        []T
}

// catchUp requires the index mutex. It copies the unindexed suffix under the
// history lock, then extracts keys outside it, advancing the cursor after each
// successful insertion so a panic leaves every earlier fact indexed exactly once.
func (i *Index[T, K]) catchUp() {
	h := i.history
	h.mu.Lock()
	var chunks []indexChunk[T]
	for segmentIndex := i.segmentIndex; segmentIndex < len(h.segments); segmentIndex++ {
		start := 0
		if segmentIndex == i.segmentIndex {
			start = i.factIndex
		}
		if pending := h.segments[segmentIndex][start:]; len(pending) != 0 {
			chunks = append(chunks, indexChunk[T]{
				segmentIndex: segmentIndex,
				factIndex:    start,
				facts:        slices.Clone(pending),
			})
		}
	}
	endSegment := len(h.segments) - 1
	endFact := len(h.segments[endSegment])
	h.mu.Unlock()

	for _, chunk := range chunks {
		i.segmentIndex, i.factIndex = chunk.segmentIndex, chunk.factIndex
		for _, fact := range chunk.facts {
			key := i.keyFn(fact)
			i.entries[key] = append(i.entries[key], fact)
			i.factIndex++
		}
	}
	i.segmentIndex, i.factIndex = endSegment, endFact
}
