package blackboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestCompleteRejectsLaterPosts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		sub, got := capture[int](b)
		defer sub.Cancel()
		b.Complete[int]()
		b.Complete[int]()
		g.Expect(errors.Is(b.Post(2), ErrTypeComplete)).To(BeTrue())
		late, replay := capture[int](b)
		defer late.Cancel()
		synctest.Wait()
		g.Expect(*got).To(Equal([]int{1}))
		g.Expect(*replay).To(Equal([]int{1}))
	})
}

func TestCompleteEmptyTypeAndRepeatedCalls(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Complete[int]()
	var callers sync.WaitGroup
	for range 20 {
		callers.Go(func() { b.Complete[int]() })
	}
	callers.Wait()
	g.Expect(errors.Is(b.Post(1), ErrTypeComplete)).To(BeTrue())
	g.Expect(b.Query(func(int) bool { return true })).To(BeEmpty())
}

func TestCompletePreservesExactTypeAndBoardIsolation(t *testing.T) {
	type clue string
	tests := map[string]func(*Blackboard) (error, error){
		"defined type": func(b *Blackboard) (error, error) {
			b.Complete[clue]()
			return b.Post(clue("sealed")), b.Post("open")
		},
		"interface type": func(b *Blackboard) (error, error) {
			b.Complete[any]()
			value := new(int)
			return b.Post[any](value), b.Post(value)
		},
		"another board": func(b *Blackboard) (error, error) {
			b.Complete[int]()
			return b.Post(1), NewBlackBoard().Post(1)
		},
	}
	for name, exercise := range tests {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			rejected, accepted := exercise(NewBlackBoard())
			g.Expect(errors.Is(rejected, ErrTypeComplete)).To(BeTrue())
			g.Expect(accepted).To(Succeed())
		})
	}
}

func TestCompleteRejectsInvalidBoards(t *testing.T) {
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			g.Expect(func() { b.Complete[int]() }).To(Panic())
		})
	}
}

func TestCompletionDrainsBeforeNotification(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(1)
		entered, release := make(chan struct{}), make(chan struct{})
		var got []int
		completions := 0
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 2 {
				close(entered)
				<-release
			}
			return nil
		}, WhenComplete(func() { completions++ }))
		defer sub.Cancel()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(completions).To(BeZero())
		b.Post(2)
		<-entered
		b.Complete[int]()
		synctest.Wait()
		beforeRelease := completions
		close(release)
		synctest.Wait()
		g.Expect(beforeRelease).To(BeZero())
		g.Expect(got).To(Equal([]int{1, 2}))
		g.Expect(completions).To(Equal(1))
		b.Complete[int]()
		sub.ClearError()
		sub.Cancel()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(completions).To(Equal(1))
	})
}

func TestCompletionLateAndEmptyHistory(t *testing.T) {
	tests := map[string]struct {
		entries   []int
		late      bool
		rejectAll bool
		want      []int
	}{
		"late replay":       {entries: []int{1, 2}, late: true, want: []int{1, 2}},
		"late empty":        {late: true},
		"idle empty":        {},
		"all filtered":      {entries: []int{1, 2}, rejectAll: true},
		"late all filtered": {entries: []int{1, 2}, late: true, rejectAll: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				for _, value := range tc.entries {
					b.Post(value)
				}
				if tc.late {
					b.Complete[int]()
				}
				var got []int
				completions := 0
				sub := b.Subscribe(func(value int) error {
					got = append(got, value)
					return nil
				}, WithFilter(func(int) bool { return !tc.rejectAll }),
					WhenComplete(func() { completions++ }))
				defer sub.Cancel()
				synctest.Wait()
				if !tc.late {
					g.Expect(completions).To(BeZero())
					b.Complete[int]()
					synctest.Wait()
				}
				g.Expect(got).To(Equal(tc.want))
				g.Expect(completions).To(Equal(1))
			})
		})
	}
}

func TestCompletionWithoutNotificationExits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(1)
		var got []int
		b.Subscribe(func(value int) error {
			got = append(got, value)
			return nil
		})
		b.Complete[int]()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))
		// The bubble cannot finish unless the worker exits without cancellation.
	})
}

func TestCompletionWaitsForFinalErrorClearance(t *testing.T) {
	tests := map[string]struct {
		entries []int
		late    bool
	}{
		"final entry":  {entries: []int{1}},
		"backlog":      {entries: []int{1, 2}},
		"late final":   {entries: []int{1}, late: true},
		"late backlog": {entries: []int{1, 2}, late: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				for _, value := range tc.entries {
					b.Post(value)
				}
				if tc.late {
					b.Complete[int]()
				}
				failure := errors.New("cannot process final entry")
				var got, examined []int
				completions := 0
				sub := b.Subscribe(func(value int) error {
					got = append(got, value)
					if value == 1 {
						return failure
					}
					return nil
				}, WithFilter(func(value int) bool {
					examined = append(examined, value)
					return true
				}), WhenComplete(func() { completions++ }))
				defer sub.Cancel()
				synctest.Wait()
				b.Complete[int]()
				synctest.Wait()
				g.Expect(sub.Error()).To(BeIdenticalTo(failure))
				g.Expect(got).To(Equal([]int{1}))
				g.Expect(examined).To(Equal([]int{1}))
				g.Expect(completions).To(BeZero())
				sub.ClearError()
				synctest.Wait()
				g.Expect(sub.Error()).To(Succeed())
				g.Expect(got).To(Equal(tc.entries))
				g.Expect(examined).To(Equal(tc.entries))
				g.Expect(completions).To(Equal(1))
			})
		})
	}
}

func TestCompletionDoesNotBlockPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})
		slowCompletions, fastCompletions := 0, 0
		slow := b.Subscribe(func(int) error {
			close(entered)
			<-release
			return nil
		}, WhenComplete(func() { slowCompletions++ }))
		defer slow.Cancel()
		b.Post(1)
		<-entered
		var got []int
		fast := b.Subscribe(func(value int) error {
			got = append(got, value)
			return nil
		}, WhenComplete(func() { fastCompletions++ }))
		defer fast.Cancel()
		b.Complete[int]()
		synctest.Wait()
		fastBeforeRelease, slowBeforeRelease := fastCompletions, slowCompletions
		close(release)
		synctest.Wait()
		g.Expect(fastBeforeRelease).To(Equal(1))
		g.Expect(slowBeforeRelease).To(BeZero())
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(fastCompletions).To(Equal(1))
		g.Expect(slowCompletions).To(Equal(1))
	})
}

func TestCompletionSuppressedByCancel(t *testing.T) {
	for _, phase := range []string{"idle", "errored", "filter", "callback"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				entered, release := make(chan struct{}), make(chan struct{})
				failure := errors.New("paused")
				completions, callbacks := 0, 0
				sub := b.Subscribe(func(int) error {
					callbacks++
					if phase == "callback" {
						close(entered)
						<-release
					}
					if phase == "errored" {
						return failure
					}
					return nil
				}, WithFilter(func(int) bool {
					if phase == "filter" {
						close(entered)
						<-release
					}
					return true
				}), WhenComplete(func() { completions++ }))
				if phase != "idle" {
					b.Post(1)
				}
				if phase == "filter" || phase == "callback" {
					<-entered
				}
				synctest.Wait()
				// Keep an idle worker from admitting completion before cancellation.
				if phase == "idle" {
					sub.Cancel()
					b.Complete[int]()
				} else {
					b.Complete[int]()
					sub.Cancel()
				}
				close(release)
				sub.ClearError()
				synctest.Wait()
				g.Expect(completions).To(BeZero())
				if phase == "idle" || phase == "filter" {
					g.Expect(callbacks).To(BeZero())
				} else {
					g.Expect(callbacks).To(Equal(1))
				}
				if phase == "errored" {
					g.Expect(sub.Error()).To(BeIdenticalTo(failure))
				}
				lateCompletions := 0
				late := b.Subscribe(func(int) error { return nil },
					WhenComplete(func() { lateCompletions++ }))
				defer late.Cancel()
				synctest.Wait()
				g.Expect(lateCompletions).To(Equal(1))
			})
		})
	}
}

func TestCancelDuringCompletionCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewGomega(func(message string, _ ...int) {
			t.Helper()
			t.Error(message)
		})
		b := NewBlackBoard()
		release := make(chan struct{})
		started, finished := 0, 0
		sub := b.Subscribe(func(int) error { return nil }, WhenComplete(func() {
			started++
			<-release
			finished++
		}))
		b.Complete[int]()
		synctest.Wait()
		g.Expect(started).To(Equal(1))
		canceled := make(chan struct{})
		go func() {
			sub.Cancel()
			close(canceled)
		}()
		<-canceled
		sub.ClearError()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(finished).To(BeZero())
		close(release)
		synctest.Wait()
		sub.Cancel()
		sub.ClearError()
		b.Complete[int]()
		synctest.Wait()
		g.Expect(started).To(Equal(1))
		g.Expect(finished).To(Equal(1))
	})
}

func TestCompletionConcurrentPostAndSubscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(-1)).To(Succeed())
		start := make(chan struct{})
		var work sync.WaitGroup
		postErrors := make([]error, 50)
		values := make([][]int, 10)
		completions := make([]int, len(values))
		for i := range postErrors {
			work.Go(func() {
				<-start
				postErrors[i] = b.Post(i)
			})
		}
		for i := range values {
			work.Go(func() {
				<-start
				b.Subscribe(func(value int) error {
					values[i] = append(values[i], value)
					return nil
				}, WhenComplete(func() { completions[i]++ }))
			})
		}
		for range 10 {
			work.Go(func() {
				<-start
				b.Complete[int]()
			})
		}
		close(start)
		work.Wait()
		g.Expect(errors.Is(b.Post(100), ErrTypeComplete)).To(BeTrue())
		synctest.Wait()
		accepted := []int{-1}
		for value, err := range postErrors {
			if err == nil {
				accepted = append(accepted, value)
			} else {
				g.Expect(errors.Is(err, ErrTypeComplete)).To(BeTrue())
			}
		}
		for i, got := range values {
			g.Expect(got).To(ConsistOf(accepted), "subscriber %d accepted entries", i)
			g.Expect(got).To(Equal(values[0]), "subscriber %d append order", i)
			g.Expect(completions[i]).To(Equal(1), "subscriber %d completion", i)
		}
	})
}

func TestCompletionCallbackReentrant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(1)
		b.Complete[int]()
		ready := make(chan struct{})
		var sub Subscription
		var replay []int
		var other []string
		var controlError, rejectedPost, acceptedPost error
		completions, replayCompletions, otherCompletions := 0, 0, 0
		sub = b.Subscribe(func(int) error { return nil }, WhenComplete(func() {
			<-ready
			completions++
			controlError = sub.Error()
			sub.ClearError()
			sub.Cancel()
			rejectedPost = b.Post(2)
			acceptedPost = b.Post("done")
			b.Complete[int]()
			b.Subscribe(func(value int) error {
				replay = append(replay, value)
				return nil
			}, WhenComplete(func() { replayCompletions++ }))
			b.Complete[string]()
			b.Subscribe(func(value string) error {
				other = append(other, value)
				return nil
			}, WhenComplete(func() { otherCompletions++ }))
		}))
		close(ready)
		synctest.Wait()
		g.Expect(controlError).To(Succeed())
		g.Expect(errors.Is(rejectedPost, ErrTypeComplete)).To(BeTrue())
		g.Expect(acceptedPost).To(Succeed())
		g.Expect(replay).To(Equal([]int{1}))
		g.Expect(other).To(Equal([]string{"done"}))
		g.Expect(completions).To(Equal(1))
		g.Expect(replayCompletions).To(Equal(1))
		g.Expect(otherCompletions).To(Equal(1))
	})
}
