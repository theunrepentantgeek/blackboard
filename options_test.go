package blackboard

import (
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestOptionsRejectInvalidInputsBeforeWorker(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*Blackboard) Subscription{
		"nil option": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil }, nil)
		},
		"nil completion": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil }, WhenComplete(nil))
		},
		"nil filter": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil }, WithFilter[int](nil))
		},
		"wrong filter type": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil },
				WithFilter(func(string) bool { return true }))
		},
		"mismatched filter replaced": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil },
				WithFilter(func(string) bool { return true }),
				WithFilter(func(int) bool { return true }))
		},
		"nil filter replaced": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil },
				WithFilter[int](nil),
				WithFilter(func(int) bool { return true }))
		},
		"nil completion replaced": func(b *Blackboard) Subscription {
			return b.Subscribe(func(int) error { return nil },
				WhenComplete(nil), WhenComplete(func(_ string) {}))
		},
	}
	for name, register := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()

				var sub Subscription
				defer func() {
					if sub.control != nil {
						sub.Cancel()
					}
				}()

				g.Expect(func() { sub = register(b) }).To(Panic())

				h := b.history[int]()
				h.mu.Lock()
				defer h.mu.Unlock()

				g.Expect(h.subscriptions).To(BeEmpty())
			})
		})
	}
}

func TestMismatchedFilterReportsFactType(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	g.Expect(func() {
		b.Subscribe(func(int) error { return nil }, WithFilter(func(string) bool { return true }))
	}).To(PanicWith("blackboard: subscription filter type does not match fact type"))
}

func TestWithFilterLastOptionWins(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())

		var got, examined []int

		firstCalls := 0

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, WithFilter(func(int) bool {
			firstCalls++

			return false
		}), WithFilter(func(value int) bool {
			examined = append(examined, value)

			return value == 2
		}))
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(firstCalls).To(BeZero())
		g.Expect(examined).To(Equal([]int{1, 2}))
		g.Expect(got).To(Equal([]int{2}))
	})
}

func TestOptionsUseIndependentConfigs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		positive := WithFilter(func(value int) bool { return value > 0 })

		var first, overridden, last []int

		before := b.Subscribe(func(value int) error {
			first = append(first, value)

			return nil
		}, positive)
		defer before.Cancel()

		middle := b.Subscribe(func(value int) error {
			overridden = append(overridden, value)

			return nil
		}, positive, WithFilter(func(value int) bool { return value < 0 }))
		defer middle.Cancel()

		after := b.Subscribe(func(value int) error {
			last = append(last, value)

			return nil
		}, positive)
		defer after.Cancel()

		g.Expect(b.Post(-1)).To(Succeed())
		g.Expect(b.Post(0)).To(Succeed())
		g.Expect(b.Post(1)).To(Succeed())
		synctest.Wait()
		g.Expect(first).To(Equal([]int{1}))
		g.Expect(overridden).To(Equal([]int{-1}))
		g.Expect(last).To(Equal([]int{1}))
	})
}

func TestOnErrorRejectsNilSynchronously(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	g.Expect(func() { OnError(nil) }).To(Panic())
}

func TestOnErrorOptionsReplaceAndCanBeReused(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	pause := OnError(func(error) ErrorResult { return PauseSubscription })
	resume := OnError(func(error) ErrorResult { return ContinueSubscription })

	var first, overridden, last config
	pause(&first)
	pause(&overridden)
	resume(&overridden)
	pause(&last)

	g.Expect(string(first.onError(nil))).To(Equal("Pause"))
	g.Expect(string(overridden.onError(nil))).To(Equal("Continue"))
	g.Expect(string(last.onError(nil))).To(Equal("Pause"))
}

func TestWhenCompleteLastOptionWins(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		first, last := 0, 0

		sub := b.Subscribe(func(int) error { return nil },
			WhenComplete(func(_ string) { first++ }),
			WhenComplete(func(_ string) { last++ }))
		defer sub.Cancel()

		openTestSource[int](b).Complete()
		openTestSource[int](b).Complete()
		synctest.Wait()
		g.Expect(first).To(BeZero())
		g.Expect(last).To(Equal(2))
	})
}

func TestWhenCancelledRejectsNilSynchronously(t *testing.T) {
	t.Parallel()
	NewWithT(t).Expect(func() { WhenCancelled(nil) }).To(Panic())
}

func TestWhenCancelledLastOptionWinsIndependently(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var events []string

		sub := b.Subscribe(func(int) error { return nil },
			WhenCancelled(func(string) { events = append(events, "replaced") }),
			WhenComplete(func(string) { events = append(events, "completed") }),
			WhenCancelled(func(string) { events = append(events, "canceled") }))
		defer sub.Cancel()

		openTestSource[int](b).Cancel()
		openTestSource[int](b).Complete()
		synctest.Wait()
		g.Expect(events).To(Equal([]string{"canceled", "completed"}))
	})
}

func TestAfterCancelationRejectsNilSynchronously(t *testing.T) {
	t.Parallel()
	NewWithT(t).Expect(func() { AfterCancelation(nil) }).To(Panic())
}

func TestAfterCancelationLastOptionWinsAndOnlyNotifiesOnCancel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var events []string

		sub := b.Subscribe(func(int) error { return nil },
			WhenComplete(func(_ string) { events = append(events, "boundary") }),
			AfterCancelation(func() { events = append(events, "replaced") }),
			AfterCancelation(func() { events = append(events, "canceled") }))
		defer sub.Cancel()

		openTestSource[int](b).Complete()
		synctest.Wait()
		g.Expect(events).To(Equal([]string{"boundary"}))
		sub.Cancel()
		synctest.Wait()
		g.Expect(events).To(Equal([]string{"boundary", "canceled"}))
	})
}
