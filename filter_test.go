package blackboard

import (
	"slices"
	"testing"
	"testing/synctest"
)

func TestFilterAppliesOnceToHistoricalAndLiveEntries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		b.Post(1)
		b.Post(2)
		b.Post(3)
		var examined, accepted []int
		sub := b.SubscribeWithFilter(func(value int) error {
			accepted = append(accepted, value)
			return nil
		}, func(value int) bool {
			examined = append(examined, value)
			return value%2 == 0
		})
		defer sub.Cancel()
		synctest.Wait()
		if !slices.Equal(examined, []int{1, 2, 3}) ||
			!slices.Equal(accepted, []int{2}) {
			t.Fatalf("historical filter = %v, accepted = %v", examined, accepted)
		}
		b.Post(4)
		b.Post(5)
		peer, all := capture[int](b)
		defer peer.Cancel()
		synctest.Wait()
		if !slices.Equal(examined, []int{1, 2, 3, 4, 5}) ||
			!slices.Equal(accepted, []int{2, 4}) ||
			!slices.Equal(*all, []int{1, 2, 3, 4, 5}) {
			t.Fatalf("filter = %v, accepted = %v, unfiltered = %v", examined, accepted, *all)
		}
	})
}

func TestFilterAndCallbackAreSerial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		filterEntered, releaseFilter := make(chan struct{}), make(chan struct{})
		callbackEntered, releaseCallback := make(chan struct{}), make(chan struct{})
		var examined, got []int
		sub := b.SubscribeWithFilter(func(value int) error {
			got = append(got, value)
			if value == 1 {
				close(callbackEntered)
				<-releaseCallback
			}
			return nil
		}, func(value int) bool {
			examined = append(examined, value)
			if value == 1 {
				close(filterEntered)
				<-releaseFilter
			}
			return true
		})
		defer sub.Cancel()
		b.Post(1)
		<-filterEntered
		b.Post(2)
		synctest.Wait()
		if !slices.Equal(examined, []int{1}) || len(got) != 0 {
			t.Errorf("processing overlapped the filter: %v, %v", examined, got)
		}
		close(releaseFilter)
		<-callbackEntered
		synctest.Wait()
		if !slices.Equal(examined, []int{1}) || !slices.Equal(got, []int{1}) {
			t.Errorf("next filter overlapped the callback: %v, %v", examined, got)
		}
		close(releaseCallback)
		synctest.Wait()
		if !slices.Equal(examined, []int{1, 2}) || !slices.Equal(got, []int{1, 2}) {
			t.Fatalf("serial filter/callback delivery = %v, %v", examined, got)
		}
	})
}

func TestFilterCanPostReentrantly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		var got []int
		sub := b.SubscribeWithFilter(func(value int) error {
			got = append(got, value)
			return nil
		}, func(value int) bool {
			if value == 1 {
				b.Post(2)
			}
			return value == 2
		})
		defer sub.Cancel()
		b.Post(1)
		synctest.Wait()
		if !slices.Equal(got, []int{2}) {
			t.Fatalf("reentrant predicate delivery = %v", got)
		}
	})
}

func TestCancelWhileFilterIsActive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})
		var got []int
		sub := b.SubscribeWithFilter(func(value int) error {
			got = append(got, value)
			return nil
		}, func(int) bool {
			close(entered)
			<-release
			return true
		})
		b.Post(1)
		<-entered
		sub.Cancel()
		close(release)
		synctest.Wait()
		if len(got) != 0 {
			t.Fatalf("callback admitted after filter cancellation: %v", got)
		}
	})
}
