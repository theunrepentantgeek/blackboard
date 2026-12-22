package blackboard

import (
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestFilterAppliesOnceToHistoricalAndLiveEntries(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())
		g.Expect(b.Post(3)).To(Succeed())

		var examined, accepted []int

		sub := b.Subscribe(func(value int) error {
			accepted = append(accepted, value)

			return nil
		}, WithFilter(func(value int) bool {
			examined = append(examined, value)

			return value%2 == 0
		}))
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1, 2, 3}))
		g.Expect(accepted).To(Equal([]int{2}))
		g.Expect(b.Post(4)).To(Succeed())
		g.Expect(b.Post(5)).To(Succeed())

		peer, all := capture[int](b)
		defer peer.Cancel()

		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1, 2, 3, 4, 5}))
		g.Expect(accepted).To(Equal([]int{2, 4}))
		g.Expect(*all).To(Equal([]int{1, 2, 3, 4, 5}))
	})
}

func TestFilterAndCallbackAreSerial(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewGomega(func(message string, _ ...int) {
			t.Helper()
			t.Error(message)
		})
		b := NewBlackBoard()
		filterEntered, releaseFilter := make(chan struct{}), make(chan struct{})
		callbackEntered, releaseCallback := make(chan struct{}), make(chan struct{})

		var examined, got []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				close(callbackEntered)
				<-releaseCallback
			}

			return nil
		}, WithFilter(func(value int) bool {
			examined = append(examined, value)
			if value == 1 {
				close(filterEntered)
				<-releaseFilter
			}

			return true
		}))
		defer sub.Cancel()

		g.Expect(b.Post(1)).To(Succeed())
		<-filterEntered
		g.Expect(b.Post(2)).To(Succeed())
		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(got).To(BeEmpty())
		close(releaseFilter)
		<-callbackEntered
		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(got).To(Equal([]int{1}))
		close(releaseCallback)
		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1, 2}))
		g.Expect(got).To(Equal([]int{1, 2}))
	})
}

func TestFilterCanPostReentrantly(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var (
			got     []int
			postErr error
		)

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, WithFilter(func(value int) bool {
			if value == 1 {
				postErr = b.Post(2)
			}

			return value == 2
		}))
		defer sub.Cancel()

		g.Expect(b.Post(1)).To(Succeed())
		synctest.Wait()
		g.Expect(postErr).To(Succeed())
		g.Expect(got).To(Equal([]int{2}))
	})
}

func TestCancelWhileFilterIsActive(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})

		var got []int

		notifications := 0
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, WithFilter(func(int) bool {
			close(entered)
			<-release

			return true
		}), AfterCancelation(func() { notifications++ }))
		g.Expect(b.Post(1)).To(Succeed())
		<-entered
		sub.Cancel()
		synctest.Wait()

		beforeRelease := notifications

		close(release)
		synctest.Wait()
		g.Expect(beforeRelease).To(BeZero())
		g.Expect(notifications).To(Equal(1))
		g.Expect(got).To(BeEmpty())
	})
}
