package blackboard

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestEachSourceClosureRecordsBoundary(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		first, err := b.Open[int]("first")
		g.Expect(err).To(Succeed())
		second, err := b.Open[int]("second")
		g.Expect(err).To(Succeed())

		completions := 0

		sub := b.Subscribe(func(int) error { return nil },
			WhenComplete(func(_ string) { completions++ }))
		defer sub.Cancel()

		first.Complete()
		synctest.Wait()
		g.Expect(completions).To(Equal(1))
		first.Complete()
		second.Complete()
		synctest.Wait()
		g.Expect(completions).To(Equal(2))
	})
}

func TestNamedCompletionsReplayInOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var live, replay []string

		sub := b.Subscribe(func(value int) error {
			live = append(live, strconv.Itoa(value))

			return nil
		}, WhenComplete(func(name string) { live = append(live, name) }))
		defer sub.Cancel()

		first, err := b.Open[int]("first")
		g.Expect(err).To(Succeed())
		second, err := b.Open[int]("second")
		g.Expect(err).To(Succeed())
		g.Expect(first.Post(1)).To(Succeed())
		first.Complete()
		g.Expect(second.Post(2)).To(Succeed())
		second.Complete()

		late := b.Subscribe(func(value int) error {
			replay = append(replay, strconv.Itoa(value))

			return nil
		}, WhenComplete(func(name string) { replay = append(replay, name) }))
		defer late.Cancel()

		synctest.Wait()
		g.Expect(live).To(Equal([]string{"1", "first", "2", "second"}))
		g.Expect(replay).To(Equal(live))
	})
}

func TestSourceCancellationDeliversLiveAndReplayedOutcomes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		subscribe := func(events *[]string) Subscription {
			return b.Subscribe(func(fact string) error {
				*events = append(*events, fact)

				return nil
			}, WithFilter(func(fact string) bool { return fact != "skip" }),
				WhenComplete(func(name string) { *events = append(*events, "completed "+name) }),
				WhenCancelled(func(name string) { *events = append(*events, "canceled "+name) }),
				AfterCancelation(func() { *events = append(*events, "shutdown") }))
		}

		var live, replay []string

		sub := subscribe(&live)
		defer sub.Cancel()

		synctest.Wait()

		first, err := b.Open[string]("first")
		g.Expect(err).To(Succeed())
		second, err := b.Open[string]("second")
		g.Expect(err).To(Succeed())
		empty, err := b.Open[string]("empty")
		g.Expect(err).To(Succeed())

		g.Expect(first.Post("partial result")).To(Succeed())
		first.Cancel()
		synctest.Wait()
		g.Expect(live).To(Equal([]string{"partial result", "canceled first"}))

		g.Expect(second.Post("result")).To(Succeed())
		g.Expect(second.Post("skip")).To(Succeed())
		second.Complete()
		empty.Cancel()

		late := subscribe(&replay)
		defer late.Cancel()

		synctest.Wait()

		want := []string{"partial result", "canceled first", "result", "completed second", "canceled empty"}
		g.Expect(live).To(Equal(want))
		g.Expect(replay).To(Equal(want))

		sub.Cancel()
		synctest.Wait()
		g.Expect(live).To(HaveLen(len(want) + 1))
		g.Expect(live[len(want)]).To(Equal("shutdown"))
	})
}

func TestSourceCancellationWaitsForEarlierError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, err := b.Open[int]("producer")
		g.Expect(err).To(Succeed())

		failure := errors.New("paused")

		var resumed, stopped []string

		sub := b.Subscribe(func(int) error { return failure },
			WhenCancelled(func(name string) { resumed = append(resumed, name) }))
		defer sub.Cancel()

		peer := b.Subscribe(func(int) error { return failure },
			WhenCancelled(func(name string) { stopped = append(stopped, name) }))
		defer peer.Cancel()

		g.Expect(source.Post(1)).To(Succeed())
		source.Cancel()
		synctest.Wait()
		g.Expect(sub.Error()).To(MatchError(failure))
		g.Expect(peer.Error()).To(MatchError(failure))
		g.Expect(resumed).To(BeEmpty())
		g.Expect(stopped).To(BeEmpty())

		peer.Cancel()
		sub.ClearError()
		synctest.Wait()
		g.Expect(resumed).To(Equal([]string{"producer"}))
		g.Expect(stopped).To(BeEmpty())
	})
}

func TestCompletionReplaysEveryBoundary(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})

		var got, replay []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				close(entered)
				<-release
			}

			return nil
		}, WhenComplete(func(_ string) { got = append(got, -1) }))
		defer sub.Cancel()

		first := openTestSource[int](b)
		g.Expect(first.Post(1)).To(Succeed())
		<-entered
		first.Complete()

		second := openTestSource[int](b)
		g.Expect(second.Post(2)).To(Succeed())
		second.Complete()
		openTestSource[int](b).Complete()
		openTestSource[int](b).Complete()

		late := b.Subscribe(func(value int) error {
			replay = append(replay, value)

			return nil
		}, WhenComplete(func(_ string) { replay = append(replay, -1) }))
		defer late.Cancel()

		close(release)
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1, -1, 2, -1, -1, -1}))
		g.Expect(replay).To(Equal(got))
	})
}

func TestCompletionDoesNotInferBoundaryFromIdleTail(t *testing.T) {
	t.Parallel()

	for _, post := range []bool{false, true} {
		t.Run(strconv.FormatBool(post), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				completions := 0

				sub := b.Subscribe(func(int) error { return nil },
					WhenComplete(func(_ string) { completions++ }))
				defer sub.Cancel()

				if post {
					g.Expect(b.Post(0)).To(Succeed())
				}

				synctest.Wait()
				g.Expect(completions).To(BeZero())

				source := openTestSource[int](b)

				synctest.Wait()
				g.Expect(completions).To(BeZero())
				source.Complete()
				synctest.Wait()
				g.Expect(completions).To(Equal(1))
			})
		})
	}
}

func TestCompletionPreservesNilFacts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source := openTestSource[any](b)
		g.Expect(source.Post(nil)).To(Succeed())
		source.Complete()
		openTestSource[any](b).Complete()

		fresh := openTestSource[any](b)
		defer fresh.Cancel()

		g.Expect(fresh.Post(nil)).To(Succeed())

		var events []string

		sub := b.Subscribe(func(value any) error {
			g.Expect(value).To(BeNil())

			events = append(events, "fact")

			return nil
		}, WhenComplete(func(_ string) { events = append(events, "completion") }))
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(events).To(Equal([]string{"fact", "completion", "completion", "fact"}))
	})
}

func TestCompletionDrainsBeforeNotification(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source := openTestSource[int](b)
		g.Expect(source.Post(1)).To(Succeed())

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
		}, WhenComplete(func(_ string) { completions++ }))
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(completions).To(BeZero())
		g.Expect(source.Post(2)).To(Succeed())
		<-entered
		source.Complete()
		synctest.Wait()

		beforeRelease := completions

		close(release)
		synctest.Wait()
		g.Expect(beforeRelease).To(BeZero())
		g.Expect(got).To(Equal([]int{1, 2}))
		g.Expect(completions).To(Equal(1))
		source.Complete()
		sub.ClearError()
		sub.Cancel()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(completions).To(Equal(1))
	})
}

func TestCompletionLateAndEmptyHistory(t *testing.T) {
	t.Parallel()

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
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()

				source := openTestSource[int](b)
				for _, value := range tc.entries {
					g.Expect(source.Post(value)).To(Succeed())
				}

				if tc.late {
					source.Complete()
				}

				var got, examined []int

				completions := 0

				sub := b.Subscribe(func(value int) error {
					got = append(got, value)

					return nil
				}, WithFilter(func(value int) bool {
					examined = append(examined, value)

					return !tc.rejectAll
				}),
					WhenComplete(func(_ string) { completions++ }))
				defer sub.Cancel()

				synctest.Wait()

				if !tc.late {
					g.Expect(completions).To(BeZero())
					source.Complete()
					synctest.Wait()
				}

				g.Expect(got).To(Equal(tc.want))
				g.Expect(examined).To(Equal(tc.entries))
				g.Expect(completions).To(Equal(1))
			})
		})
	}
}

func TestCompletionWithoutNotificationContinues(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())

		var got []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		})
		defer sub.Cancel()

		openTestSource[int](b).Complete()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))

		source := openTestSource[int](b)
		g.Expect(source.Post(2)).To(Succeed())
		source.Complete()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1, 2}))
	})
}

func TestCompletionWaitsForFinalErrorClearance(t *testing.T) {
	t.Parallel()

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
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()

				source := openTestSource[int](b)
				for _, value := range tc.entries {
					g.Expect(source.Post(value)).To(Succeed())
				}

				if tc.late {
					source.Complete()
				}

				failure := errors.New("cannot process final entry")

				var got, examined, events []int

				completions := 0

				sub := b.Subscribe(func(value int) error {
					got = append(got, value)

					events = append(events, value)
					if value == 1 {
						return failure
					}

					return nil
				}, WithFilter(func(value int) bool {
					examined = append(examined, value)

					return true
				}), WhenComplete(func(_ string) {
					completions++

					events = append(events, -1)
				}))
				defer sub.Cancel()

				synctest.Wait()
				source.Complete()

				later := openTestSource[int](b)
				g.Expect(later.Post(3)).To(Succeed())
				later.Complete()
				synctest.Wait()
				g.Expect(sub.Error()).To(BeIdenticalTo(failure))
				g.Expect(got).To(Equal([]int{1}))
				g.Expect(examined).To(Equal([]int{1}))
				g.Expect(completions).To(BeZero())
				g.Expect(events).To(Equal([]int{1}))
				sub.ClearError()
				synctest.Wait()
				g.Expect(sub.Error()).To(Succeed())
				g.Expect(got).To(Equal(append(tc.entries, 3)))
				g.Expect(examined).To(Equal(append(tc.entries, 3)))
				g.Expect(completions).To(Equal(2))
				g.Expect(events).To(Equal(append(append([]int{}, tc.entries...), -1, 3, -1)))
			})
		})
	}
}

func TestRetainedBoundariesFollowErrorHandlerDecisions(t *testing.T) {
	t.Parallel()

	for _, decision := range []ErrorResult{PauseSubscription, ContinueSubscription} {
		t.Run(string(decision), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)

				b := NewBlackBoard()
				for _, value := range []string{"first", "second"} {
					source := openTestSource[string](b)
					g.Expect(source.Post(value)).To(Succeed())
					source.Complete()
				}

				var events []string

				handleSubscription := func(value string) error {
					events = append(events, value)

					return errors.New(value)
				}
				handleError := func(err error) ErrorResult {
					events = append(events, "handle "+err.Error())

					return decision
				}
				handleComplete := func(_ string) {
					events = append(events, "complete")
				}

				sub := b.Subscribe(
					handleSubscription,
					OnError(handleError),
					WhenComplete(handleComplete),
				)
				defer sub.Cancel()

				synctest.Wait()

				if decision == PauseSubscription {
					g.Expect(events).To(HaveExactElements("first", "handle first"))
					g.Expect(sub.Error()).To(MatchError("first"))
					sub.ClearError()
					synctest.Wait()
					g.Expect(events).To(HaveExactElements(
						"first", "handle first", "complete", "second", "handle second",
					))
					g.Expect(sub.Error()).To(MatchError("second"))
					sub.ClearError()
					synctest.Wait()
				}

				g.Expect(events).To(HaveExactElements(
					"first", "handle first", "complete", "second", "handle second", "complete",
				))
				g.Expect(sub.Error()).To(Succeed())
			})
		})
	}
}

func TestCompletionDoesNotBlockPeer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source := openTestSource[int](b)
		entered, release := make(chan struct{}), make(chan struct{})
		slowCompletions, fastCompletions := 0, 0

		slow := b.Subscribe(func(int) error {
			close(entered)
			<-release

			return nil
		}, WhenComplete(func(_ string) { slowCompletions++ }))
		defer slow.Cancel()

		g.Expect(source.Post(1)).To(Succeed())
		<-entered

		var got []int

		fast := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, WhenComplete(func(_ string) { fastCompletions++ }))
		defer fast.Cancel()

		source.Complete()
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
	t.Parallel()

	for phase, wantCallbacks := range map[string]int{"idle": 0, "errored": 1, "filter": 0, "callback": 1} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				source := openTestSource[int](b)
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
				}), WhenComplete(func(_ string) { completions++ }))

				if phase != "idle" {
					g.Expect(source.Post(1)).To(Succeed())
				}

				if phase == "filter" || phase == "callback" {
					<-entered
				}

				synctest.Wait()
				// Keep an idle worker from admitting completion before cancellation.
				if phase == "idle" {
					sub.Cancel()
					source.Complete()
				} else {
					source.Complete()
					sub.Cancel()
				}

				close(release)
				sub.ClearError()
				synctest.Wait()
				g.Expect(completions).To(BeZero())

				g.Expect(callbacks).To(Equal(wantCallbacks))

				if phase == "errored" {
					g.Expect(sub.Error()).To(BeIdenticalTo(failure))
				}

				lateCompletions := 0

				late := b.Subscribe(func(int) error { return nil },
					WhenComplete(func(_ string) { lateCompletions++ }))
				defer late.Cancel()

				synctest.Wait()
				g.Expect(lateCompletions).To(Equal(1))
			})
		})
	}
}

func TestCancelDuringCompletionCallback(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewGomega(func(message string, _ ...int) {
			t.Helper()
			t.Error(message)
		})
		b := NewBlackBoard()
		release := make(chan struct{})
		started, finished := 0, 0

		var shutdown []int

		sub := b.Subscribe(func(int) error { return nil }, WhenComplete(func(_ string) {
			started++

			<-release

			finished++
		}), AfterCancelation(func() { shutdown = append(shutdown, finished) }))
		openTestSource[int](b).Complete()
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
		synctest.Wait()
		g.Expect(shutdown).To(BeEmpty())
		close(release)
		synctest.Wait()
		sub.Cancel()
		sub.ClearError()
		openTestSource[int](b).Complete()
		synctest.Wait()
		g.Expect(started).To(Equal(1))
		g.Expect(finished).To(Equal(1))
		g.Expect(shutdown).To(Equal([]int{1}))
	})
}

func TestCompletionConcurrentPostAndSubscribe(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(-1)).To(Succeed())
		source := openTestSource[int](b)
		start := make(chan struct{})

		var work sync.WaitGroup

		postErrors := make([]error, 50)
		values := make([][]int, 10)
		completions := make([]int, len(values))
		subs := make([]Subscription, len(values))

		for i := range postErrors {
			work.Go(func() {
				<-start

				postErrors[i] = source.Post(i)
			})
		}

		for i := range values {
			work.Go(func() {
				<-start

				subs[i] = b.Subscribe(func(value int) error {
					values[i] = append(values[i], value)

					return nil
				}, WhenComplete(func(_ string) { completions[i]++ }))
			})
		}

		for range 10 {
			work.Go(func() {
				<-start
				source.Complete()
			})
		}

		close(start)
		work.Wait()

		defer func() {
			for _, sub := range subs {
				sub.Cancel()
			}
		}()

		g.Expect(source.Post(100)).To(MatchError(ErrSourceClosed))
		synctest.Wait()

		accepted := []int{-1}

		for value, err := range postErrors {
			if err == nil {
				accepted = append(accepted, value)
			} else {
				g.Expect(errors.Is(err, ErrSourceClosed)).To(BeTrue())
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
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		openTestSource[int](b).Complete()

		ready := make(chan struct{})

		var (
			sub, late, otherSub                    Subscription
			got, replay                            []int
			other                                  []string
			controlError, acceptedPost, sourcePost error
		)

		completions, replayCompletions, otherCompletions := 0, 0, 0

		sub = b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, WhenComplete(func(_ string) {
			<-ready

			completions++
			controlError = sub.Error()
			sub.ClearError()
			sub.Cancel()

			fresh := openTestSource[int](b)
			sourcePost = fresh.Post(2)
			fresh.Complete()

			acceptedPost = b.Post("done")
			late = b.Subscribe(func(value int) error {
				replay = append(replay, value)

				return nil
			}, WhenComplete(func(_ string) { replayCompletions++ }))
			openTestSource[string](b).Complete()
			otherSub = b.Subscribe(func(value string) error {
				other = append(other, value)

				return nil
			}, WhenComplete(func(_ string) { otherCompletions++ }))
		}))
		defer sub.Cancel()

		close(ready)
		synctest.Wait()

		defer late.Cancel()
		defer otherSub.Cancel()

		g.Expect(controlError).To(Succeed())
		g.Expect(sourcePost).To(Succeed())
		g.Expect(acceptedPost).To(Succeed())
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(replay).To(Equal([]int{1, 2}))
		g.Expect(other).To(Equal([]string{"done"}))
		g.Expect(completions).To(Equal(1))
		g.Expect(replayCompletions).To(Equal(2))
		g.Expect(otherCompletions).To(Equal(1))
	})
}

func TestCompletionCallbackSerializesReentrantLifetime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())

		entered, release := make(chan struct{}), make(chan struct{})

		var (
			events, peerEvents, snapshot []int
			postError                    error
		)

		completions := 0

		sub := b.Subscribe(func(value int) error {
			events = append(events, value)

			return nil
		}, WhenComplete(func(_ string) {
			completions++

			events = append(events, -1)

			if completions == 1 {
				fresh := openTestSource[int](b)
				postError = fresh.Post(2)
				fresh.Complete()

				snapshot = b.Query(func(int) bool { return true })

				close(entered)
				<-release

				events = append(events, -2)
			}
		}))
		defer sub.Cancel()

		peer := b.Subscribe(func(value int) error {
			peerEvents = append(peerEvents, value)

			return nil
		}, WhenComplete(func(_ string) { peerEvents = append(peerEvents, -1) }))
		defer peer.Cancel()

		openTestSource[int](b).Complete()
		<-entered
		synctest.Wait()
		g.Expect(postError).To(Succeed())
		g.Expect(snapshot).To(Equal([]int{1, 2}))
		g.Expect(events).To(Equal([]int{1, -1}))
		g.Expect(peerEvents).To(Equal([]int{1, -1, 2, -1}))
		close(release)
		synctest.Wait()
		g.Expect(events).To(Equal([]int{1, -1, -2, 2, -1}))
	})
}
