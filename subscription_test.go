package blackboard

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
)

func TestSubscribeReplaysHistoryAndContinuesLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		b.Post(1)
		b.Post(2)
		sub, got := capture[int](b)
		synctest.Wait()
		if !slices.Equal(*got, []int{1, 2}) {
			t.Fatalf("historical delivery = %v", *got)
		}
		b.Post(3)
		b.Post(4)
		synctest.Wait()
		if !slices.Equal(*got, []int{1, 2, 3, 4}) {
			t.Fatalf("continuous delivery = %v", *got)
		}
		sub.Cancel()
		late, replay := capture[int](b)
		synctest.Wait()
		if !slices.Equal(*replay, []int{1, 2, 3, 4}) {
			t.Fatalf("independent late replay = %v", *replay)
		}
		late.Cancel()
	})
}

func TestSubscribeMatchesExactTypesAndNilValues(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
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
		defined, gotDefined := capture[clue](b)
		interfaces, gotInterfaces := capture[any](b)
		pointers, gotPointers := capture[*int](b)
		synctest.Wait()
		if !slices.Equal(*gotStrings, []string{"string"}) ||
			!slices.Equal(*gotDefined, []clue{"defined"}) ||
			!reflect.DeepEqual(*gotInterfaces, []any{value, nil}) ||
			!reflect.DeepEqual(*gotPointers, []*int{nil}) {
			t.Fatalf("cross-type or cross-cause delivery: %v %v %v %v",
				*gotStrings, *gotDefined, *gotInterfaces, *gotPointers)
		}
		strings.Cancel()
		defined.Cancel()
		interfaces.Cancel()
		pointers.Cancel()
	})
}

func TestSubscribeConcurrentRegistrationAndPosting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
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
		for i := range 100 {
			work.Go(func() {
				<-start
				b.Post(i)
			})
		}
		close(start)
		work.Wait()
		synctest.Wait()
		for i, result := range results {
			subs[i].Cancel()
			if !slices.Equal(*result, *results[0]) {
				t.Fatalf("subscriber %d observed a different append order", i)
			}
			got := slices.Clone(*result)
			slices.Sort(got)
			want := make([]int, 100)
			for j := range want {
				want[j] = j
			}
			if !slices.Equal(got, want) {
				t.Fatalf("subscriber %d got %v, want each value 0..99 once", i, got)
			}
		}
	})
}

func TestCancelIdleSubscriptionAndCopiedHandle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		sub, got := capture[int](b)
		synctest.Wait()
		copy := sub
		copy.Cancel()
		sub.Cancel()
		b.Post(1)
		synctest.Wait()
		if len(*got) != 0 {
			t.Fatalf("canceled subscription delivered %v", *got)
		}
		// The synctest bubble cannot finish until the canceled worker exits.
	})
}

func TestCancelDoesNotWaitForActiveCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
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
		b.Post(1)
		<-entered
		b.Post(2)
		sub.Cancel()
		b.Post(3)
		close(release)
		synctest.Wait()
		if !slices.Equal(got, []int{1}) {
			t.Fatalf("callbacks after cancellation = %v", got)
		}
	})
}

func TestCallbackCanCancelItsOwnSubscription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		b.Post(1)
		b.Post(2)
		ready := make(chan struct{})
		var sub Subscription
		var got []int
		sub = b.Subscribe(func(value int) error {
			<-ready
			got = append(got, value)
			sub.Cancel()
			return nil
		})
		close(ready)
		synctest.Wait()
		if !slices.Equal(got, []int{1}) {
			t.Fatalf("self-canceling delivery = %v", got)
		}
	})
}

func TestCallbackErrorPausesSubscription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		failure := errors.New("participant failed")
		var got []int
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			return failure
		})
		if err := sub.Error(); err != nil {
			t.Fatalf("initial error = %v", err)
		}
		b.Post(1)
		b.Post(2)
		synctest.Wait()
		if sub.Error() != failure || !slices.Equal(got, []int{1}) {
			t.Fatalf("error = %v, deliveries = %v", sub.Error(), got)
		}
		sub.Cancel()
	})
}

func TestSlowParticipantDoesNotBlockPostingOrPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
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
		if !slices.Equal(*fastValues, []int{1, 2}) {
			t.Errorf("independent peer stalled: %v", *fastValues)
		}
		if !slices.Equal(slowValues, []int{1}) {
			t.Errorf("callbacks overlapped: %v", slowValues)
		}
		close(release)
		synctest.Wait()
		if !slices.Equal(slowValues, []int{1, 2}) {
			t.Fatalf("serial delivery after release = %v", slowValues)
		}
	})
}

func TestSubscribeWakesAtIdleBoundaries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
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
		if !slices.Equal(got, []int{1, 2}) {
			t.Fatalf("coalesced delivery = %v", got)
		}
		for i := 3; i <= 20; i++ {
			b.Post(i)
			synctest.Wait()
			if len(got) != i || got[i-1] != i {
				t.Fatalf("idle wakeup %d: delivery = %v", i, got)
			}
		}
	})
}

func TestCallbackCanPostSubscribeAndInspectItsHandle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		var sub, nested Subscription
		var got []int
		var replay *[]int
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
		if !slices.Equal(got, []int{1, 2}) || replay == nil ||
			!slices.Equal(*replay, []int{1, 2}) {
			t.Fatalf("reentrant delivery = %v, nested = %v", got, replay)
		}
	})
}

func capture[T any](b *Blackboard) (Subscription, *[]T) {
	var got []T
	sub := b.Subscribe(func(value T) error {
		got = append(got, value)
		return nil
	})
	return sub, &got
}
