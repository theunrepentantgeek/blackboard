package blackboard

import (
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestSubscribeRejectsNilUserFunctions(t *testing.T) {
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
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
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
	g := NewWithT(t)
	var sub Subscription
	g.Expect(sub.Cancel).To(Panic())
	g.Expect(func() { sub.Error() }).To(Panic())
	g.Expect(sub.ClearError).To(Panic())
}
