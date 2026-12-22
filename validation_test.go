package blackboard

import (
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestSubscribeRejectsNilUserFunctions(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*Blackboard) Subscription{
		"callback": func(b *Blackboard) Subscription {
			return b.Subscribe[int](nil)
		},
		"filtered callback": func(b *Blackboard) Subscription {
			return b.Subscribe[int](nil, WithFilter(func(int) bool { return true }))
		},
		"filter": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil }, WithFilter[int](nil))
		},
	}
	for name, register := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()

				var returned Subscription
				defer func() {
					if returned.control != nil {
						returned.Cancel()
					}
				}()

				g.Expect(func() { returned = register(b) }).To(Panic())

				h := b.history[int]()
				h.mu.Lock()
				defer h.mu.Unlock()

				g.Expect(h.subscriptions).To(BeEmpty())
			})
		})
	}
}

func TestSubscribeRejectsInvalidBoards(t *testing.T) {
	t.Parallel()

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			callback := func(int) error { return nil }

			g.Expect(func() { b.Subscribe(callback) }).To(Panic())
			g.Expect(func() {
				b.Subscribe(callback, WithFilter(func(int) bool { return true }))
			}).To(Panic())
		})
	}
}

func TestZeroSubscriptionControlsPanic(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	var sub Subscription
	g.Expect(sub.Cancel).To(Panic())
	g.Expect(func() { _ = sub.Error() }).To(Panic())
	g.Expect(sub.ClearError).To(Panic())
}

func TestHistoryConsumersRejectInvalidKindsWithoutHoldingLocks(t *testing.T) {
	t.Parallel()

	for _, kind := range []itemKind{"", "Unexpected"} {
		for name, consumer := range map[string]func(*Blackboard) func() []int{
			"query": func(b *Blackboard) func() []int {
				return func() []int { return b.Query(func(int) bool { return true }) }
			},
			"index": func(b *Blackboard) func() []int {
				index := b.CreateIndex(func(int) int { return 0 })

				return func() []int { return index.Lookup(0) }
			},
		} {
			t.Run(name+"/"+string(kind), func(t *testing.T) {
				t.Parallel()
				g := NewWithT(t)
				b := NewBlackBoard()
				read := consumer(b)
				h := b.history[int]()
				h.mu.Lock()
				h.items = append(h.items, item[int]{kind: kind, fact: 1})
				h.mu.Unlock()

				g.Expect(func() { read() }).To(PanicWith(MatchRegexp("invalid history item kind")))

				if !h.mu.TryLock() {
					t.Fatal("history mutex held after invalid-kind panic")
				}
				h.items[0].kind = itemKindFact
				h.mu.Unlock()
				g.Expect(b.Post(2)).To(Succeed())
				g.Expect(read()).To(Equal([]int{1, 2}))
			})
		}
	}
}
