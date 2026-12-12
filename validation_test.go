package blackboard

import (
	"testing"
	"testing/synctest"
)

func TestSubscribeRejectsNilUserFunctions(t *testing.T) {
	tests := map[string]func(*Blackboard) Subscription{
		"callback": func(b *Blackboard) Subscription {
			return b.Subscribe[int](nil)
		},
		"filtered callback": func(b *Blackboard) Subscription {
			return b.SubscribeWithFilter[int](nil, func(int) bool { return true })
		},
		"filter": func(b *Blackboard) Subscription {
			return b.SubscribeWithFilter(func(int) error { return nil }, nil)
		},
	}
	for name, register := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := NewBlackBoard()
				var returned Subscription
				mustPanic(t, func() { returned = register(b) })
				if returned.control != nil {
					returned.Cancel()
				}
				h := b.history[int]()
				h.mu.Lock()
				defer h.mu.Unlock()
				if len(h.subscriptions) != 0 {
					t.Fatal("invalid registration left an active worker")
				}
			})
		})
	}
}

func TestSubscribeRejectsInvalidBoards(t *testing.T) {
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			callback := func(int) error { return nil }
			mustPanic(t, func() { b.Subscribe(callback) })
			mustPanic(t, func() {
				b.SubscribeWithFilter(callback, func(int) bool { return true })
			})
		})
	}
}

func TestZeroSubscriptionControlsPanic(t *testing.T) {
	var sub Subscription
	mustPanic(t, sub.Cancel)
	mustPanic(t, func() { sub.Error() })
	mustPanic(t, sub.ClearError)
}
