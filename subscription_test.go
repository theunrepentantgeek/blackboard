package blackboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestSubscribeReplaysHistoryAndContinuesLive(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(1)
		b.Post(2)

		sub, got := capture[int](b)
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(*got).To(Equal([]int{1, 2}))
		b.Post(3)
		b.Post(4)
		synctest.Wait()
		g.Expect(*got).To(Equal([]int{1, 2, 3, 4}))
		sub.Cancel()

		late, replay := capture[int](b)
		defer late.Cancel()

		synctest.Wait()
		g.Expect(*replay).To(Equal([]int{1, 2, 3, 4}))
	})
}

func TestSubscribeMatchesExactTypesAndNilValues(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)

		type clue string

		b := NewBlackBoard()
		other := NewBlackBoard()
		value := new(int)

		b.Post("string")
		b.Post(clue("defined"))
		b.Post[any](value)
		b.Post[any](nil)
		b.Post[*int](nil)
		other.Post("other cause")

		strings, gotStrings := capture[string](b)
		defer strings.Cancel()

		defined, gotDefined := capture[clue](b)
		defer defined.Cancel()

		interfaces, gotInterfaces := capture[any](b)
		defer interfaces.Cancel()

		pointers, gotPointers := capture[*int](b)
		defer pointers.Cancel()

		synctest.Wait()
		g.Expect(*gotStrings).To(Equal([]string{"string"}))
		g.Expect(*gotDefined).To(Equal([]clue{"defined"}))
		g.Expect(*gotInterfaces).To(Equal([]any{value, nil}))
		g.Expect(*gotPointers).To(Equal([]*int{nil}))
	})
}

func TestSubscribeConcurrentRegistrationAndPosting(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var work sync.WaitGroup

		start := make(chan struct{})
		subs := make([]Subscription, 10)

		results := make([]*[]int, len(subs))
		for i := range subs {
			work.Go(func() {
				<-start

				subs[i], results[i] = capture[int](b)
			})
		}

		want := make([]int, 100)
		for i := range want {
			want[i] = i

			work.Go(func() {
				<-start

				b.Post(i)
			})
		}

		close(start)
		work.Wait()

		for _, sub := range subs {
			defer sub.Cancel()
		}

		synctest.Wait()

		for i, result := range results {
			g.Expect(*result).To(Equal(*results[0]), "subscriber %d append order", i)
			g.Expect(*result).To(ConsistOf(want), "subscriber %d contributions", i)
		}
	})
}

func TestCancelIdleSubscriptionAndCopiedHandle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		release := make(chan struct{})

		finishNotification := sync.OnceFunc(func() { close(release) })
		defer finishNotification()

		var got []int

		notifications := 0

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, AfterCancelation(func() {
			notifications++

			<-release
		}))
		defer sub.Cancel()

		synctest.Wait()

		var callers sync.WaitGroup

		for range 3 {
			handle := sub
			callers.Go(handle.Cancel)
		}

		callers.Wait()
		b.Post(1)
		synctest.Wait()
		g.Expect(notifications).To(Equal(1))
		g.Expect(got).To(BeEmpty())
		finishNotification()
		synctest.Wait()
		g.Expect(notifications).To(Equal(1))
	})
}

func TestCancelDoesNotWaitForActiveCallback(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source := openTestSource[int](b)
		entered, release := make(chan struct{}), make(chan struct{})

		finishCallback := sync.OnceFunc(func() { close(release) })
		defer finishCallback()

		var got []int

		notifications, completions := 0, 0

		var sub Subscription

		sub = b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				close(entered)
				<-release
			}

			return nil
		}, WhenComplete(func(_ string) { completions++ }), AfterCancelation(func() {
			sub.Cancel()
			sub.ClearError()
			_ = sub.Error()
			notifications++
		}))
		defer sub.Cancel()

		source.Post(1)
		<-entered
		source.Post(2)
		source.Complete()

		canceled := make(chan struct{})

		go func() {
			sub.Cancel()
			close(canceled)
		}()

		synctest.Wait()
		g.Expect(canceled).To(BeClosed())
		g.Expect(notifications).To(BeZero())
		finishCallback()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(notifications).To(Equal(1))
		g.Expect(completions).To(BeZero())
	})
}

func TestCallbackCanCancelItsOwnSubscription(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(1)
		b.Post(2)

		ready := make(chan struct{})

		var (
			sub    Subscription
			got    []int
			events []string
		)

		sub = b.Subscribe(func(value int) error {
			<-ready

			got = append(got, value)

			sub.Cancel()

			events = append(events, "cancel returned")

			return nil
		}, AfterCancelation(func() { events = append(events, "notified") }))
		defer sub.Cancel()

		close(ready)
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(events).To(Equal([]string{"cancel returned", "notified"}))
	})
}

func TestCallbackErrorPausesSubscription(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		failure := errors.New("participant failed")

		var got []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return failure
		})
		defer sub.Cancel()

		g.Expect(sub.Error()).To(Succeed())
		b.Post(1)
		b.Post(2)
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(got).To(Equal([]int{1}))
	})
}

func TestSlowParticipantDoesNotBlockPostingOrPeer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewGomega(func(message string, _ ...int) {
			t.Helper()
			t.Error(message)
		})
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})

		var slowValues []int

		slow := b.Subscribe(func(value int) error {
			slowValues = append(slowValues, value)
			if value == 1 {
				close(entered)
				<-release
			}

			return nil
		})
		defer slow.Cancel()

		fast, fastValues := capture[int](b)
		defer fast.Cancel()

		b.Post(1)
		<-entered

		posted := make(chan struct{})

		go func() {
			b.Post(2)
			close(posted)
		}()

		<-posted
		synctest.Wait()
		g.Expect(*fastValues).To(Equal([]int{1, 2}))
		g.Expect(slowValues).To(Equal([]int{1}))
		close(release)
		synctest.Wait()
		g.Expect(slowValues).To(Equal([]int{1, 2}))
	})
}

func TestSubscribeWakesAtIdleBoundaries(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})

		var got []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				close(entered)
				<-release
			}

			return nil
		})
		defer sub.Cancel()

		synctest.Wait()
		b.Post(1)
		<-entered
		b.Post(2)
		close(release)
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1, 2}))

		for i := 3; i <= 20; i++ {
			b.Post(i)
			synctest.Wait()
			g.Expect(got).To(HaveLen(i), "idle wakeup %d", i)
			g.Expect(got[i-1]).To(Equal(i))
		}
	})
}

func TestCallbackCanPostSubscribeAndInspectItsHandle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var (
			sub, nested Subscription
			got         []int
			replay      *[]int
		)

		sub = b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				b.Post(2)
				nested, replay = capture[int](b)

				if err := sub.Error(); err != nil {
					return err
				}
			}

			return nil
		})
		defer sub.Cancel()

		b.Post(1)
		synctest.Wait()
		nested.Cancel()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(got).To(Equal([]int{1, 2}))
		g.Expect(replay).NotTo(BeNil())
		g.Expect(*replay).To(Equal([]int{1, 2}))
	})
}

func capture[F any](b *Blackboard) (Subscription, *[]F) {
	var got []F

	sub := b.Subscribe(func(value F) error {
		got = append(got, value)

		return nil
	})

	return sub, &got
}
