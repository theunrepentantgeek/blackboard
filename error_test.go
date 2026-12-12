package blackboard

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
)

func TestClearErrorResumesAfterFailedEntryWithoutNewPost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		failure := errors.New("cannot process clue")
		var examined, got []int
		sub := b.SubscribeWithFilter(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return failure
			}
			return nil
		}, func(value int) bool {
			examined = append(examined, value)
			return true
		})
		defer sub.Cancel()
		b.Post(1)
		b.Post(2)
		synctest.Wait()
		b.Post(3)
		peer, peerValues := capture[int](b)
		defer peer.Cancel()
		synctest.Wait()
		if sub.Error() != failure || !slices.Equal(got, []int{1}) ||
			!slices.Equal(examined, []int{1}) {
			t.Fatalf("paused error = %v, callbacks = %v, filters = %v", sub.Error(), got, examined)
		}
		if !slices.Equal(*peerValues, []int{1, 2, 3}) {
			t.Fatalf("errored participant blocked peer: %v", *peerValues)
		}
		sub.ClearError()
		synctest.Wait()
		if sub.Error() != nil || !slices.Equal(got, []int{1, 2, 3}) ||
			!slices.Equal(examined, []int{1, 2, 3}) {
			t.Fatalf("recovered error = %v, callbacks = %v, filters = %v", sub.Error(), got, examined)
		}
	})
}

func TestClearDuringCallbackDoesNotPreclearFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})
		failure := errors.New("later failure")
		var got []int
		var sub Subscription
		sub = b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				sub.ClearError()
				close(entered)
				<-release
				return failure
			}
			return nil
		})
		defer sub.Cancel()
		sub.ClearError()
		b.Post(1)
		<-entered
		sub.ClearError()
		b.Post(2)
		close(release)
		synctest.Wait()
		if sub.Error() != failure || !slices.Equal(got, []int{1}) {
			t.Fatalf("failure was pre-cleared: %v, %v", sub.Error(), got)
		}
		sub.ClearError()
		synctest.Wait()
		if sub.Error() != nil || !slices.Equal(got, []int{1, 2}) {
			t.Fatalf("recovery = %v, %v", sub.Error(), got)
		}
	})
}

func TestRepeatedErrorsRemainObservableAfterCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		first, second := errors.New("first"), errors.New("second")
		var got []int
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return first
			}
			return second
		})
		b.Post(1)
		b.Post(2)
		b.Post(3)
		synctest.Wait()
		if sub.Error() != first {
			t.Fatalf("first error = %v", sub.Error())
		}
		sub.ClearError()
		synctest.Wait()
		if sub.Error() != second || !slices.Equal(got, []int{1, 2}) {
			t.Fatalf("second error = %v, deliveries = %v", sub.Error(), got)
		}
		sub.Cancel()
		sub.ClearError()
		b.Post(4)
		synctest.Wait()
		if sub.Error() != second || !slices.Equal(got, []int{1, 2}) {
			t.Fatalf("cancellation lost error or restarted delivery: %v, %v", sub.Error(), got)
		}
	})
}

func TestCanceledCallbackCanStillReportItsError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})
		failure := errors.New("active callback failed")
		sub := b.Subscribe(func(int) error {
			close(entered)
			<-release
			return failure
		})
		b.Post(1)
		<-entered
		sub.Cancel()
		sub.ClearError()
		close(release)
		synctest.Wait()
		sub.ClearError()
		if sub.Error() != failure {
			t.Fatalf("canceled callback error = %v", sub.Error())
		}
	})
}

func TestConcurrentControlsCannotRestartCanceledSubscription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		failure := errors.New("paused")
		var got []int
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			return failure
		})
		b.Post(1)
		synctest.Wait()
		var controls sync.WaitGroup
		start := make(chan struct{})
		for range 100 {
			copy := sub
			controls.Go(func() {
				<-start
				copy.Error()
				copy.ClearError()
				copy.Cancel()
			})
		}
		close(start)
		controls.Wait()
		b.Post(2)
		sub.ClearError()
		synctest.Wait()
		if !slices.Equal(got, []int{1}) {
			t.Fatalf("concurrent controls restarted delivery: %v", got)
		}
	})
}
