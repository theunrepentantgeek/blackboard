package blackboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestClearErrorResumesAfterFailedEntryWithoutNewPost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		failure := errors.New("cannot process clue")
		var examined, got []int
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return failure
			}
			return nil
		}, WithFilter(func(value int) bool {
			examined = append(examined, value)
			return true
		}))
		defer sub.Cancel()
		b.Post(1)
		b.Post(2)
		synctest.Wait()
		b.Post(3)
		peer, peerValues := capture[int](b)
		defer peer.Cancel()
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(*peerValues).To(Equal([]int{1, 2, 3}))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(got).To(Equal([]int{1, 2, 3}))
		g.Expect(examined).To(Equal([]int{1, 2, 3}))
	})
}

func TestClearDuringCallbackDoesNotPreclearFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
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
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(got).To(Equal([]int{1}))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(got).To(Equal([]int{1, 2}))
	})
}

func TestRepeatedErrorsRemainObservableAfterCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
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
		defer sub.Cancel()
		b.Post(1)
		b.Post(2)
		b.Post(3)
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(first))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(second))
		g.Expect(got).To(Equal([]int{1, 2}))
		sub.Cancel()
		sub.ClearError()
		b.Post(4)
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(second))
		g.Expect(got).To(Equal([]int{1, 2}))
	})
}

func TestCanceledCallbackCanStillReportItsError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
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
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
	})
}

func TestConcurrentControlsCannotRestartCanceledSubscription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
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
		g.Expect(got).To(Equal([]int{1}))
	})
}
